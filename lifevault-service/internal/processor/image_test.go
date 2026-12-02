package processor

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestImageProcessorProcessCreatesJPEGVariantsAndCleansTemp(t *testing.T) {
	requireImageProcessor(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "input.png")
	writeTestPNG(t, inputPath, 640, 400)
	outputDir := filepath.Join(baseDir, "output")

	processor := NewImageProcessor(ImageProcessorOptions{TempRoot: baseDir})
	result, err := processor.Process(context.Background(), inputPath, outputDir)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if result == nil || result.ThumbnailPath == "" || result.PreviewPath == "" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.ThumbnailPath == inputPath || result.PreviewPath == inputPath {
		t.Fatal("processor must not overwrite the source image")
	}
	for _, path := range []string{result.ThumbnailPath, result.PreviewPath} {
		assertImageJPEG(t, path)
	}
	thumbnailWidth, thumbnailHeight := decodeImageSize(t, result.ThumbnailPath)
	if thumbnailWidth != 320 || thumbnailHeight != 200 {
		t.Fatalf("thumbnail dimensions = %dx%d, want 320x200", thumbnailWidth, thumbnailHeight)
	}
	previewWidth, previewHeight := decodeImageSize(t, result.PreviewPath)
	if previewWidth != 640 || previewHeight != 400 {
		t.Fatalf("preview dimensions = %dx%d, want 640x400", previewWidth, previewHeight)
	}
	assertNoImageTempWorkdir(t, baseDir)
}

func TestImageProcessorPreservesExifOrientation(t *testing.T) {
	requireImageProcessor(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "oriented.jpg")
	writeTestJPEGWithOrientation(t, inputPath, 800, 400, 6)

	result, err := NewImageProcessor(ImageProcessorOptions{TempRoot: baseDir}).Process(
		context.Background(), inputPath, filepath.Join(baseDir, "output"),
	)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	thumbnailWidth, thumbnailHeight := decodeImageSize(t, result.ThumbnailPath)
	if thumbnailWidth != 160 || thumbnailHeight != 320 {
		t.Fatalf("oriented thumbnail dimensions = %dx%d, want 160x320", thumbnailWidth, thumbnailHeight)
	}
	previewWidth, previewHeight := decodeImageSize(t, result.PreviewPath)
	if previewWidth != 400 || previewHeight != 800 {
		t.Fatalf("oriented preview dimensions = %dx%d, want 400x800", previewWidth, previewHeight)
	}
	assertNoImageTempWorkdir(t, baseDir)
}

func TestImageProcessorRejectsOversizedInputAndCleansTemp(t *testing.T) {
	requireImageProcessor(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "input.jpg")
	writeTestJPEG(t, inputPath, 64, 64)

	_, err := NewImageProcessor(ImageProcessorOptions{
		TempRoot:      baseDir,
		MaxInputBytes: 1,
	}).Process(context.Background(), inputPath, filepath.Join(baseDir, "output"))
	if !errors.Is(err, ErrImageInputTooLarge) {
		t.Fatalf("Process() error = %v, want ErrImageInputTooLarge", err)
	}
	assertNoImageTempWorkdir(t, baseDir)
}

func TestImageProcessorRejectsCorruptImageAndCleansTemp(t *testing.T) {
	requireImageProcessor(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "broken.jpg")
	if err := os.WriteFile(inputPath, []byte("not an image"), 0o644); err != nil {
		t.Fatalf("write corrupt input: %v", err)
	}

	_, err := NewImageProcessor(ImageProcessorOptions{TempRoot: baseDir}).Process(
		context.Background(), inputPath, filepath.Join(baseDir, "output"),
	)
	if !errors.Is(err, ErrImageProcessFailed) {
		t.Fatalf("Process() error = %v, want ErrImageProcessFailed", err)
	}
	assertNoImageTempWorkdir(t, baseDir)
}

func TestImageProcessorCleansTempOnCancellation(t *testing.T) {
	requireImageProcessor(t)
	baseDir := t.TempDir()
	inputPath := filepath.Join(baseDir, "input.jpg")
	writeTestJPEG(t, inputPath, 640, 400)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := NewImageProcessor(ImageProcessorOptions{TempRoot: baseDir}).Process(
		ctx, inputPath, filepath.Join(baseDir, "output"),
	)
	if !errors.Is(err, ErrImageProcessTimeout) {
		t.Fatalf("Process() error = %v, want ErrImageProcessTimeout", err)
	}
	assertNoImageTempWorkdir(t, baseDir)
}

func TestImageProcessorReportsHEIFCapability(t *testing.T) {
	if err := CheckImageProcessorCapabilities(); err != nil {
		if errors.Is(err, ErrImageProcessorMissing) || errors.Is(err, ErrImageHEIFUnsupported) {
			t.Skipf("image processor dependency unavailable: %v", err)
		}
		t.Fatalf("CheckImageProcessorCapabilities() error = %v", err)
	}
}

func requireImageProcessor(t *testing.T) {
	t.Helper()
	if err := CheckImageProcessorCapabilities(); err != nil {
		if errors.Is(err, ErrImageProcessorMissing) || errors.Is(err, ErrImageHEIFUnsupported) {
			t.Skipf("image processor dependency unavailable: %v", err)
		}
		t.Fatalf("image processor capability check failed: %v", err)
	}
}

func assertImageJPEG(t *testing.T, path string) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()
	header := make([]byte, 512)
	n, err := io.ReadFull(file, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("read %s: %v", path, err)
	}
	if n == 0 || !bytes.HasPrefix(header[:n], []byte{0xff, 0xd8}) {
		t.Fatalf("%s is not a JPEG", path)
	}
	if contentType := imageType(header[:n]); contentType != "image/jpeg" {
		t.Fatalf("%s content type = %s, want image/jpeg", path, contentType)
	}
	assertFileExists(t, path)
}

func imageType(header []byte) string {
	if len(header) >= 2 && header[0] == 0xff && header[1] == 0xd8 {
		return "image/jpeg"
	}
	return ""
}

func decodeImageSize(t *testing.T, path string) (int, int) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return config.Width, config.Height
}

func writeTestPNG(t *testing.T, path string, width, height int) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer file.Close()
	if err := png.Encode(file, testImage(width, height)); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

func writeTestJPEG(t *testing.T, path string, width, height int) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer file.Close()
	if err := jpeg.Encode(file, testImage(width, height), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

func writeTestJPEGWithOrientation(t *testing.T, path string, width, height, orientation uint16) {
	t.Helper()
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, testImage(int(width), int(height)), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode oriented jpeg: %v", err)
	}
	jpegBytes := encoded.Bytes()
	exif := make([]byte, 30)
	copy(exif, []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00"))
	binary.LittleEndian.PutUint16(exif[16:18], 0x0112)
	binary.LittleEndian.PutUint16(exif[18:20], 3)
	binary.LittleEndian.PutUint32(exif[20:24], 1)
	binary.LittleEndian.PutUint16(exif[24:26], orientation)
	// The TIFF IFD ends with a four-byte pointer to the next IFD (zero here).
	segmentLength := len(exif) + 2
	segment := make([]byte, 4+len(exif))
	segment[0] = 0xff
	segment[1] = 0xe1
	binary.BigEndian.PutUint16(segment[2:4], uint16(segmentLength))
	copy(segment[4:], exif)
	out := make([]byte, 0, len(jpegBytes)+len(segment))
	out = append(out, jpegBytes[:2]...)
	out = append(out, segment...)
	out = append(out, jpegBytes[2:]...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatalf("write oriented jpeg: %v", err)
	}
}

func testImage(width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 0x7f, A: 0xff})
		}
	}
	return img
}

func assertNoImageTempWorkdir(t *testing.T, baseDir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(baseDir, "lifevault-image-*"))
	if err != nil {
		t.Fatalf("glob image temp workdirs: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("image temp workdirs not cleaned: %v", matches)
	}
}
