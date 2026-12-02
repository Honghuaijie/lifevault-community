package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/bootstrap"
	"lifevault-service/internal/configenv"
	"lifevault-service/internal/data"
	"lifevault-service/internal/logger"
	"lifevault-service/internal/processor"
	"lifevault-service/internal/storage"
	"lifevault-service/internal/storage/cos"
	"lifevault-service/internal/worker"

	"github.com/go-kratos/kratos/v2/log"
)

var (
	flagconf = flag.String("conf", "../../configs", "config path")
	curEnv   = flag.String("env", "local", "config env")
	Version  = "v0.1.0"
	once     = flag.Bool("once", false, "process at most one v2 task and exit")
	owner    = flag.Int("owner", 0, "restrict controlled run to one owner")
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--cover-child" {
		if err := runCoverChild(os.Args[2:]); err != nil {
			log.Fatalf("cover child failed: %v", err)
		}
		return
	}
	flag.Parse()
	bc, cleanup, err := bootstrap.Load(*flagconf, *curEnv)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	defer cleanup()
	if err := configenv.ValidateDatabase(bc.Data); err != nil {
		log.Fatalf("invalid database config: %v", err)
	}
	if err := configenv.ValidateCOS(bc.Storage); err != nil {
		log.Fatalf("invalid cos config: %v", err)
	}
	if err := processor.CheckImageProcessorCapabilities(); err != nil {
		log.Fatalf("image processor unavailable: %v", err)
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		log.Fatalf("ffmpeg unavailable: %v", err)
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		log.Fatalf("ffprobe unavailable: %v", err)
	}

	if *owner < 0 || int64(*owner) > 2147483647 {
		log.Fatal("invalid owner filter")
	}
	if bc.Worker == nil || bc.Worker.Concurrency != 1 {
		log.Fatal("media v2 requires concurrency=1 per temp root")
	}
	if bc.Worker.GetRecycleInterval() == nil || bc.Worker.GetRecycleInterval().AsDuration() <= 0 {
		log.Fatal("worker recycle_interval must be positive")
	}
	options := worker.MediaV2Options{TempRoot: bc.Worker.TempRoot, MinFreeBytes: bc.Worker.MinFreeBytes, WorkspaceBytes: bc.Worker.WorkspaceBudgetBytes, MaxOriginalBytes: bc.Worker.MaxOriginalBytes, MaxCoverBytes: bc.Worker.MaxCoverBytes, Retention: bc.Worker.TempRetention.AsDuration(), Lease: bc.Worker.LeaseTtl.AsDuration(), Heartbeat: bc.Worker.HeartbeatInterval.AsDuration(), Timeout: bc.Worker.TaskTimeout.AsDuration()}
	limits := bc.Storage.GetCos()
	if limits.Region != "ap-shanghai" {
		log.Fatal("media v2 worker requires Shanghai COS (ap-shanghai)")
	}
	if limits.MaxImageBytes <= 0 || limits.MaxVideoBytes <= 0 || limits.MaxImageBytes > biz.MediaMaxImageSizeBytes || limits.MaxVideoBytes > biz.MediaMaxVideoSizeBytes || options.MaxOriginalBytes < limits.MaxImageBytes || options.MaxOriginalBytes < limits.MaxVideoBytes || bc.Worker.MaxImagePixels <= 0 || bc.Worker.MaxVideoDuration.AsDuration() <= 0 || bc.Worker.ImageProcessMaxMemoryBytes <= 0 {
		log.Fatal("explicit matching API/worker media limits are required")
	}
	if options.WorkspaceBytes-options.MaxOriginalBytes-options.MaxCoverBytes < 1048576 {
		log.Fatal("workspace needs an additional 1 MiB frame budget")
	}
	if err := options.Validate(); err != nil {
		log.Fatalf("invalid media v2 configuration: %v", err)
	}

	appLogger := logger.NewLogger("lifevault-media-worker", bc.Logging)
	db, err := data.NewDB(bc.Data)
	if err != nil {
		log.Fatalf("failed to init database: %v", err)
	}
	dataStore, closeData, err := data.NewData(bc.Data, appLogger, db)
	if err != nil {
		log.Fatalf("failed to init data: %v", err)
	}
	defer closeData()
	objects, closeCOS, err := cos.NewCOSStorage(bc.Storage, appLogger)
	if err != nil {
		log.Fatalf("failed to init cos: %v", err)
	}
	defer closeCOS()

	derivatives, ok := objects.(storage.DerivativeStorage)
	if !ok {
		log.Fatal("derivative storage unavailable")
	}
	executable, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve worker executable: %v", err)
	}
	w := &worker.MediaWorkerV2{Jobs: data.NewMediaJobRepo(dataStore, appLogger).(biz.MediaLeaseRepo), Medias: data.NewMediaRepo(dataStore, appLogger), Objects: derivatives,
		Images:  worker.SubprocessCoverProcessor{Executable: executable, Kind: "image", MaxInputBytes: limits.MaxImageBytes, MaxPixels: bc.Worker.MaxImagePixels, MaxOutputBytes: options.MaxCoverBytes, MaxMemoryBytes: bc.Worker.ImageProcessMaxMemoryBytes},
		Videos:  worker.SubprocessCoverProcessor{Executable: executable, Kind: "video", MaxInputBytes: limits.MaxVideoBytes, MaxPixels: bc.Worker.MaxImagePixels, MaxOutputBytes: options.MaxCoverBytes, MaxMemoryBytes: bc.Worker.ImageProcessMaxMemoryBytes, MaxDuration: bc.Worker.MaxVideoDuration.AsDuration()},
		Options: options, Logger: appLogger, OwnerID: int32(*owner)}
	recycle := worker.NewRecycleWorker(worker.RecycleWorkerOptions{Medias: w.Medias.(worker.RecycleMediaRepo), Events: data.NewEventRepo(dataStore, appLogger).(worker.RecycleEventRepo), Jobs: w.Jobs, Objects: objects, Batch: 50, Logger: appLogger})
	uploads := &worker.UploadCleanupWorker{Sessions: data.NewMediaUploadSessionRepo(dataStore, appLogger).(worker.ExpiredUploadRepo), Objects: objects, Batch: 50, Logger: appLogger}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	runMaintenance := func() error {
		uploadErr := uploads.RunOnce(ctx)
		recycleErr := recycle.RunOnce(ctx, time.Now().UTC())
		if uploadErr != nil {
			uploadErr = fmt.Errorf("upload cleanup: %w", uploadErr)
		}
		if recycleErr != nil {
			recycleErr = fmt.Errorf("recycle sweep: %w", recycleErr)
		}
		return errors.Join(uploadErr, recycleErr)
	}
	var maintenanceErr error
	if *once {
		maintenanceErr = runMaintenance()
	} else {
		go func() {
			if err := runMaintenance(); err != nil && ctx.Err() == nil {
				log.Errorf("maintenance failed: %v", err)
			}
			ticker := time.NewTicker(bc.Worker.GetRecycleInterval().AsDuration())
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := runMaintenance(); err != nil && ctx.Err() == nil {
						log.Errorf("maintenance failed: %v", err)
					}
				}
			}
		}()
	}
	workerID, _ := os.Hostname()
	workerErr := w.Run(ctx, fmt.Sprintf("%s-media-worker-%d", workerID, os.Getpid()), *once)
	if errors.Is(workerErr, context.Canceled) {
		workerErr = nil
	}
	if err := errors.Join(maintenanceErr, workerErr); err != nil {
		log.Fatalf("media worker stopped: %v", err)
	}
}

func runCoverChild(args []string) error {
	if len(args) != 8 {
		return fmt.Errorf("invalid cover child arguments")
	}
	kind, input, output := args[0], args[1], args[2]
	values := make([]int64, 5)
	for i, value := range args[3:] {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return err
		}
		values[i] = parsed
	}
	if values[2] <= 0 || values[3] <= 0 {
		return fmt.Errorf("invalid child resource limits")
	}
	if err := setChildMemoryLimit(values[3]); err != nil {
		return err
	}
	ctx := context.Background()
	if kind == "image" {
		_, err := processor.NewImageProcessor(processor.ImageProcessorOptions{MaxInputBytes: values[0], MaxPixels: values[1], MaxOutputBytes: values[2]}).ProcessCover(ctx, input, output)
		return err
	}
	if kind == "video" {
		_, err := processor.NewVideoProcessor(processor.VideoProcessorOptions{TaskTimeout: 10 * time.Minute, MaxDuration: time.Duration(values[4]), MaxOutputBytes: values[2]}).ProcessCover(ctx, input, output)
		return err
	}
	return fmt.Errorf("invalid cover child kind")
}
