package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"lifevault-service/internal/auth"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/bootstrap"
	"lifevault-service/internal/configenv"
	"lifevault-service/internal/data"
	"lifevault-service/internal/logger"

	"github.com/go-kratos/kratos/v2/log"
)

const (
	minUsernameLength = 3
	maxUsernameLength = 64
	minPasswordLength = 8
	maxPasswordLength = 128
)

type setPasswordArgs struct {
	Username string
}

type passwordReader interface {
	ReadPassword(prompt string) (string, error)
}

type setPasswordCommand struct {
	uc             *biz.AccountUsecase
	passwordReader passwordReader
	now            func() time.Time
}

func newSetPasswordCommand(accounts biz.AccountRepo, sessions biz.SessionRepo, tx biz.Transaction, logger log.Logger) *setPasswordCommand {
	return &setPasswordCommand{
		uc:             biz.NewAccountUsecase(accounts, sessions, tx, logger),
		passwordReader: newTerminalPasswordReader(os.Stdin, os.Stdout),
		now:            func() time.Time { return time.Now().UTC() },
	}
}

func (c *setPasswordCommand) run(ctx context.Context, args setPasswordArgs) error {
	username := biz.NormalizeUsername(args.Username)
	if err := validateUsername(username); err != nil {
		return err
	}

	password, err := readConfirmedPassword(c.passwordReader)
	if err != nil {
		return err
	}

	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}

	return c.uc.SetPassword(ctx, username, passwordHash, c.now().UTC())
}

type terminalPasswordReader struct {
	in         *os.File
	out        io.Writer
	lineReader *bufio.Reader
}

func newTerminalPasswordReader(in *os.File, out io.Writer) *terminalPasswordReader {
	return &terminalPasswordReader{
		in:         in,
		out:        out,
		lineReader: bufio.NewReader(in),
	}
}

func (r *terminalPasswordReader) ReadPassword(prompt string) (string, error) {
	if _, err := fmt.Fprint(r.out, prompt); err != nil {
		return "", err
	}

	if value, err := readPasswordWithoutEcho(r.in); err == nil {
		if _, err := fmt.Fprintln(r.out); err != nil {
			return "", err
		}
		return value, nil
	} else if !errors.Is(err, errNotTerminal) {
		return "", err
	}

	line, err := r.lineReader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func readConfirmedPassword(reader passwordReader) (string, error) {
	password, err := reader.ReadPassword("Enter password: ")
	if err != nil {
		return "", err
	}
	if err := validatePassword(password); err != nil {
		return "", err
	}

	confirmed, err := reader.ReadPassword("Confirm password: ")
	if err != nil {
		return "", err
	}
	if password != confirmed {
		return "", fmt.Errorf("password confirmation mismatch")
	}
	return password, nil
}

func validateUsername(username string) error {
	if length := len(username); length < minUsernameLength || length > maxUsernameLength {
		return fmt.Errorf("username length must be between %d and %d characters", minUsernameLength, maxUsernameLength)
	}
	return nil
}

func validatePassword(password string) error {
	if length := len(password); length < minPasswordLength || length > maxPasswordLength {
		return fmt.Errorf("password length must be between %d and %d characters", minPasswordLength, maxPasswordLength)
	}
	return nil
}

func main() {
	confPath := flag.String("conf", "../../configs", "config path")
	env := flag.String("env", "local", "config env, eg: local")
	flag.Parse()

	if flag.NArg() == 0 {
		log.Fatalf("missing command")
	}

	switch flag.Arg(0) {
	case "set-password":
		runSetPassword(*confPath, *env, flag.Args()[1:])
	default:
		log.Fatalf("unsupported command: %s", flag.Arg(0))
	}
}

func runSetPassword(confPath, env string, args []string) {
	fs := flag.NewFlagSet("set-password", flag.ExitOnError)
	username := fs.String("username", "", "account username")
	if err := fs.Parse(args); err != nil {
		log.Fatalf("parse set-password flags: %v", err)
	}

	bootstrapConfig, cleanup, err := bootstrap.Load(confPath, env)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	defer cleanup()

	if err := configenv.ValidateDatabase(bootstrapConfig.Data); err != nil {
		log.Fatalf("invalid database config: %v", err)
	}

	appLogger := logger.NewLogger("lifevault-account", bootstrapConfig.Logging)
	db, err := data.NewDB(bootstrapConfig.Data)
	if err != nil {
		log.Fatalf("init db: %v", err)
	}
	dataLayer, dataCleanup, err := data.NewData(bootstrapConfig.Data, appLogger, db)
	if err != nil {
		log.Fatalf("init data: %v", err)
	}
	defer dataCleanup()

	command := newSetPasswordCommand(
		data.NewAccountRepo(dataLayer, appLogger),
		data.NewSessionRepo(dataLayer, appLogger),
		data.NewTransaction(dataLayer),
		appLogger,
	)
	if err := command.run(context.Background(), setPasswordArgs{Username: *username}); err != nil {
		log.Fatalf("set password: %v", err)
	}
}
