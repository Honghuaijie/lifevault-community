package processor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	ErrVideoProcessFailed    = errors.New("video processing failed")
	ErrVideoProcessTimeout   = errors.New("video processing timed out")
	ErrVideoDurationExceeded = errors.New("video duration exceeds limit")
	ErrVideoProcessorMissing = errors.New("video processor dependency unavailable")
)

const (
	defaultVideoTaskTimeout = 2 * time.Minute
	defaultVideoMaxDuration = 30 * time.Minute
	defaultVideoOutputLimit = int64(200 << 20)
)

type VideoProcessorOptions struct {
	FFmpegPath     string
	FFprobePath    string
	TempRoot       string
	TaskTimeout    time.Duration
	MaxDuration    time.Duration
	MaxOutputBytes int64
}

type VideoProcessResult struct {
	PreviewPath string
	CoverPath   string
}

type VideoProcessor struct {
	ffmpegPath     string
	ffprobePath    string
	tempRoot       string
	taskTimeout    time.Duration
	maxDuration    time.Duration
	maxOutputBytes int64
}

func NewVideoProcessor(options VideoProcessorOptions) *VideoProcessor {
	ffmpegPath := strings.TrimSpace(options.FFmpegPath)
	if ffmpegPath == "" {
		ffmpegPath = "ffmpeg"
	}
	ffprobePath := strings.TrimSpace(options.FFprobePath)
	if ffprobePath == "" {
		ffprobePath = "ffprobe"
	}
	taskTimeout := options.TaskTimeout
	if taskTimeout <= 0 {
		taskTimeout = defaultVideoTaskTimeout
	}
	maxDuration := options.MaxDuration
	if maxDuration <= 0 {
		maxDuration = defaultVideoMaxDuration
	}
	maxOutputBytes := options.MaxOutputBytes
	if maxOutputBytes <= 0 {
		maxOutputBytes = defaultVideoOutputLimit
	}
	return &VideoProcessor{
		ffmpegPath:     ffmpegPath,
		ffprobePath:    ffprobePath,
		tempRoot:       options.TempRoot,
		taskTimeout:    taskTimeout,
		maxDuration:    maxDuration,
		maxOutputBytes: maxOutputBytes,
	}
}

func (p *VideoProcessor) Process(ctx context.Context, inputPath string, outputDir string) (*VideoProcessResult, error) {
	if p == nil {
		p = NewVideoProcessor(VideoProcessorOptions{})
	}
	inputPath = strings.TrimSpace(inputPath)
	outputDir = strings.TrimSpace(outputDir)
	if inputPath == "" || outputDir == "" {
		return nil, fmt.Errorf("%w: input path or output dir is empty", ErrVideoProcessFailed)
	}
	if err := p.ensureDependencies(); err != nil {
		return nil, err
	}
	if err := ensureRegularFile(inputPath); err != nil {
		return nil, err
	}

	duration, err := p.probeDuration(ctx, inputPath)
	if err != nil {
		return nil, err
	}
	if duration > p.maxDuration {
		return nil, fmt.Errorf("%w: got %s max %s", ErrVideoDurationExceeded, duration, p.maxDuration)
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, fmt.Errorf("%w: create output dir", ErrVideoProcessFailed)
	}

	workDir, err := os.MkdirTemp(p.tempRoot, "lifevault-video-*")
	if err != nil {
		return nil, fmt.Errorf("%w: create temp dir", ErrVideoProcessFailed)
	}
	defer os.RemoveAll(workDir)

	previewTmp := filepath.Join(workDir, "preview.mp4")
	coverTmp := filepath.Join(workDir, "cover.jpg")
	previewFinal := filepath.Join(outputDir, "preview.mp4")
	coverFinal := filepath.Join(outputDir, "cover.jpg")

	// 预览视频统一转成 yuv420p 的 mp4，保证浏览器端可直接播放。
	if err := p.runFFmpeg(ctx, []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-y",
		"-i", inputPath,
		"-map", "0:v:0",
		"-map", "0:a?",
		"-c:v", "libx264",
		"-c:a", "aac",
		"-b:a", "128k",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		"-preset", "veryfast",
		"-vf", "scale='min(1920,iw)':'min(1080,ih)':force_original_aspect_ratio=decrease",
		"-fs", strconv.FormatInt(p.maxOutputBytes, 10),
		previewTmp,
	}); err != nil {
		return nil, err
	}

	coverOffset := "2"
	if duration < 2*time.Second {
		coverOffset = "0"
	}
	// 封面固定取 2 秒帧；短视频退回到 0 秒，避免 seek 超出范围。
	if err := p.runFFmpeg(ctx, []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-y",
		"-ss", coverOffset,
		"-i", inputPath,
		"-frames:v", "1",
		"-q:v", "2",
		coverTmp,
	}); err != nil {
		return nil, err
	}

	if err := moveGeneratedFile(previewTmp, previewFinal); err != nil {
		return nil, err
	}
	if err := moveGeneratedFile(coverTmp, coverFinal); err != nil {
		return nil, err
	}
	return &VideoProcessResult{
		PreviewPath: previewFinal,
		CoverPath:   coverFinal,
	}, nil
}

func (p *VideoProcessor) ensureDependencies() error {
	if _, err := exec.LookPath(p.ffmpegPath); err != nil {
		return fmt.Errorf("%w: ffmpeg not found", ErrVideoProcessorMissing)
	}
	if _, err := exec.LookPath(p.ffprobePath); err != nil {
		return fmt.Errorf("%w: ffprobe not found", ErrVideoProcessorMissing)
	}
	return nil
}

func ensureRegularFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%w: stat input", ErrVideoProcessFailed)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return fmt.Errorf("%w: invalid input file", ErrVideoProcessFailed)
	}
	return nil
}

func (p *VideoProcessor) probeDuration(ctx context.Context, inputPath string) (time.Duration, error) {
	probeCtx, cancel := context.WithTimeout(ctx, p.taskTimeout)
	defer cancel()
	cmd := exec.CommandContext(
		probeCtx,
		p.ffprobePath,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		inputPath,
	)
	output, err := cmd.Output()
	if err != nil {
		return 0, classifyVideoProcessError(err, probeCtx.Err())
	}
	raw := strings.TrimSpace(string(output))
	if raw == "" {
		return 0, fmt.Errorf("%w: empty ffprobe duration", ErrVideoProcessFailed)
	}
	seconds, err := strconv.ParseFloat(raw, 64)
	if err != nil || seconds <= 0 {
		return 0, fmt.Errorf("%w: invalid ffprobe duration", ErrVideoProcessFailed)
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

func (p *VideoProcessor) runFFmpeg(ctx context.Context, args []string) error {
	runCtx, cancel := context.WithTimeout(ctx, p.taskTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, p.ffmpegPath, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		err = classifyVideoProcessError(err, runCtx.Err())
		if len(strings.TrimSpace(string(output))) == 0 {
			return err
		}
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func classifyVideoProcessError(err error, ctxErr error) error {
	if ctxErr != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return ErrVideoProcessTimeout
	}
	return ErrVideoProcessFailed
}

func moveGeneratedFile(src string, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("%w: missing generated file", ErrVideoProcessFailed)
	}
	if info.Size() <= 0 {
		return fmt.Errorf("%w: generated file is empty", ErrVideoProcessFailed)
	}
	if err := os.RemoveAll(dst); err != nil {
		return fmt.Errorf("%w: cleanup output path", ErrVideoProcessFailed)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("%w: move generated file", ErrVideoProcessFailed)
	}
	return nil
}
