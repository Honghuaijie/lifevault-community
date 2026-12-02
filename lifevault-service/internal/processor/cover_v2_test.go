package processor

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCoverV2ProducesSquareWithoutPreview(t *testing.T) {
	requireImageProcessor(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "source.png")
	writeTestPNG(t, input, 40, 20)
	output := filepath.Join(dir, "out")
	result, err := NewImageProcessor(ImageProcessorOptions{}).ProcessCover(context.Background(), input, output)
	if err != nil {
		t.Fatal(err)
	}
	w, h := decodeImageSize(t, result)
	if w != 480 || h != 480 {
		t.Fatalf("got %dx%d", w, h)
	}
	if _, err := os.Stat(filepath.Join(output, "preview.jpg")); !os.IsNotExist(err) {
		t.Fatal("unexpected preview")
	}
}

func TestVideoCoverV2ShortAndNormalKeepOriginal(t *testing.T) {
	requireFFmpeg(t)
	requireImageProcessor(t)
	for _, duration := range []time.Duration{time.Second, 3 * time.Second} {
		t.Run(duration.String(), func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "source.mp4")
			createSyntheticVideo(t, input, duration)
			before, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(dir, "out")
			cover, err := NewVideoProcessor(VideoProcessorOptions{}).ProcessCover(context.Background(), input, output)
			if err != nil {
				t.Fatal(err)
			}
			w, h := decodeImageSize(t, cover)
			if w != 480 || h != 480 {
				t.Fatalf("cover=%dx%d", w, h)
			}
			after, _ := os.ReadFile(input)
			if !bytes.Equal(before, after) {
				t.Fatal("original changed")
			}
			entries, _ := os.ReadDir(output)
			if len(entries) != 1 || entries[0].Name() != "cover.jpg" {
				t.Fatalf("unexpected derivatives: %v", entries)
			}
		})
	}
}
