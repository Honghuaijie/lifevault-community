package processor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/davidbyttow/govips/v2/vips"
)

func TestLoadCoverThumbnailFromLargeJPEG(t *testing.T) {
	path := largeCoverJPEG(t)
	thumbnail, err := loadCoverThumbnail(path)
	if err != nil {
		t.Fatal(err)
	}
	defer thumbnail.Close()
	if thumbnail.Width() != 480 || thumbnail.Height() != 480 {
		t.Fatalf("thumbnail dimensions = %dx%d", thumbnail.Width(), thumbnail.Height())
	}
}

func TestImageCoverAccepts6528x4896WithinConfiguredPixelLimit(t *testing.T) {
	path := largeCoverJPEG(t)
	output, err := NewImageProcessor(ImageProcessorOptions{MaxPixels: 40_000_000}).ProcessCover(context.Background(), path, filepath.Join(t.TempDir(), "output"))
	if err != nil {
		t.Fatal(err)
	}
	width, height := decodeImageSize(t, output)
	if width != 480 || height != 480 {
		t.Fatalf("cover dimensions = %dx%d", width, height)
	}
}

func TestImageCoverKeepsConfiguredPixelLimit(t *testing.T) {
	path := largeCoverJPEG(t)
	if _, err := NewImageProcessor(ImageProcessorOptions{MaxPixels: 20_000_000}).ProcessCover(context.Background(), path, filepath.Join(t.TempDir(), "rejected")); !errors.Is(err, ErrImageInputTooLarge) {
		t.Fatalf("20 MP limit error = %v, want ErrImageInputTooLarge", err)
	}
}

func largeCoverJPEG(t *testing.T) string {
	t.Helper()
	requireImageProcessor(t)
	path := filepath.Join(t.TempDir(), "6528x4896.jpg")
	image, err := vips.Black(6528, 4896)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _, err := image.ExportJpeg(&vips.JpegExportParams{Quality: 80})
	image.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
