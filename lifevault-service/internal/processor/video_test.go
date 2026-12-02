package processor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestVideoProcessorProcessCreatesPreviewAndCover(t *testing.T) {
	requireFFmpeg(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "input.mp4")
	createSyntheticVideo(t, inputPath, time.Second)

	outputDir := filepath.Join(baseDir, "output")
	processor := NewVideoProcessor(VideoProcessorOptions{
		TempRoot:    baseDir,
		TaskTimeout: 10 * time.Second,
		MaxDuration: 2 * time.Minute,
	})

	result, err := processor.Process(context.Background(), inputPath, outputDir)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if result.PreviewPath == "" || result.CoverPath == "" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if filepath.Ext(result.PreviewPath) != ".mp4" || filepath.Ext(result.CoverPath) != ".jpg" {
		t.Fatalf("unexpected output paths: %+v", result)
	}
	assertFileExists(t, result.PreviewPath)
	assertFileExists(t, result.CoverPath)
	assertNoTempWorkdir(t, baseDir)
}

func TestVideoProcessorProcessPreservesAudioInPreview(t *testing.T) {
	requireFFmpeg(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "input-with-audio.mp4")
	createSyntheticVideoWithAudio(t, inputPath, time.Second)

	processor := NewVideoProcessor(VideoProcessorOptions{
		TempRoot:    baseDir,
		TaskTimeout: 10 * time.Second,
		MaxDuration: 2 * time.Minute,
	})
	result, err := processor.Process(context.Background(), inputPath, filepath.Join(baseDir, "output"))
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}

	cmd := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_type", "-of", "default=noprint_wrappers=1:nokey=1", result.PreviewPath)
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffprobe preview audio failed: %v", err)
	}
	if string(output) != "audio\n" {
		t.Fatalf("preview audio stream = %q, want audio", string(output))
	}
}

func TestVideoProcessorRejectsInvalidInput(t *testing.T) {
	requireFFmpeg(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "broken.mp4")
	if err := os.WriteFile(inputPath, []byte("not-a-real-video"), 0o644); err != nil {
		t.Fatalf("write invalid input: %v", err)
	}

	processor := NewVideoProcessor(VideoProcessorOptions{
		TempRoot:    baseDir,
		TaskTimeout: 10 * time.Second,
		MaxDuration: time.Minute,
	})

	_, err := processor.Process(context.Background(), inputPath, filepath.Join(baseDir, "output"))
	if !errors.Is(err, ErrVideoProcessFailed) {
		t.Fatalf("Process() error = %v, want ErrVideoProcessFailed", err)
	}
	assertNoTempWorkdir(t, baseDir)
}

func TestVideoProcessorHonorsContextTimeout(t *testing.T) {
	requireFFmpeg(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "input.mp4")
	createSyntheticVideo(t, inputPath, 3*time.Second)

	processor := NewVideoProcessor(VideoProcessorOptions{
		TempRoot:    baseDir,
		TaskTimeout: 10 * time.Second,
		MaxDuration: 2 * time.Minute,
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)

	_, err := processor.Process(ctx, inputPath, filepath.Join(baseDir, "output"))
	if !errors.Is(err, ErrVideoProcessTimeout) {
		t.Fatalf("Process() error = %v, want ErrVideoProcessTimeout", err)
	}
	assertNoTempWorkdir(t, baseDir)
}

func TestVideoProcessorRejectsVideoLongerThanLimit(t *testing.T) {
	requireFFmpeg(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "long.mp4")
	createSyntheticVideo(t, inputPath, 3*time.Second)

	processor := NewVideoProcessor(VideoProcessorOptions{
		TempRoot:    baseDir,
		TaskTimeout: 10 * time.Second,
		MaxDuration: time.Second,
	})

	_, err := processor.Process(context.Background(), inputPath, filepath.Join(baseDir, "output"))
	if !errors.Is(err, ErrVideoDurationExceeded) {
		t.Fatalf("Process() error = %v, want ErrVideoDurationExceeded", err)
	}
	assertNoTempWorkdir(t, baseDir)
}

func requireFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
}

func createSyntheticVideo(t *testing.T, outputPath string, duration time.Duration) {
	t.Helper()
	cmd := exec.Command(
		"ffmpeg",
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-f", "lavfi",
		"-i", "testsrc=size=640x360:rate=24",
		"-t", duration.String(),
		"-pix_fmt", "yuv420p",
		outputPath,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("createSyntheticVideo failed: %v (%s)", err, string(output))
	}
}

func createSyntheticVideoWithAudio(t *testing.T, outputPath string, duration time.Duration) {
	t.Helper()
	cmd := exec.Command(
		"ffmpeg",
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-f", "lavfi",
		"-i", "testsrc=size=640x360:rate=24",
		"-f", "lavfi",
		"-i", "sine=frequency=1000:sample_rate=48000",
		"-t", duration.String(),
		"-c:v", "libx264",
		"-c:a", "aac",
		"-shortest",
		"-pix_fmt", "yuv420p",
		outputPath,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("createSyntheticVideoWithAudio failed: %v (%s)", err, string(output))
	}
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if info.Size() <= 0 {
		t.Fatalf("file %s is empty", path)
	}
}

func assertNoTempWorkdir(t *testing.T, baseDir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(baseDir, "lifevault-video-*"))
	if err != nil {
		t.Fatalf("glob temp workdirs: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("temp workdirs not cleaned: %v", matches)
	}
}
