package processor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/davidbyttow/govips/v2/vips"
)

var (
	ErrImageProcessFailed    = errors.New("image processing failed")
	ErrImageProcessTimeout   = errors.New("image processing timed out")
	ErrImageInputTooLarge    = errors.New("image input exceeds limit")
	ErrImageProcessorMissing = errors.New("image processor dependency unavailable")
	ErrImageHEIFUnsupported  = errors.New("image HEIF support unavailable")
)

const (
	defaultImageMaxInputBytes = int64(50 << 20)
	thumbnailMaxSide          = 320
	previewMaxSide            = 2048
)

type ImageProcessorOptions struct {
	TempRoot       string
	MaxInputBytes  int64
	MaxPixels      int64
	MaxOutputBytes int64
}

type ImageProcessResult struct {
	ThumbnailPath string
	PreviewPath   string
}

type ImageProcessor struct {
	tempRoot       string
	maxInputBytes  int64
	maxPixels      int64
	maxOutputBytes int64
}

var (
	imageVipsOnce sync.Once
	imageVipsErr  error
	imageHEIFOK   bool
)

// NewImageProcessor constructs a libvips-backed processor. libvips is started
// lazily by CheckImageProcessorCapabilities so API startup does not require a
// native dependency until a worker actually processes an image.
func NewImageProcessor(options ImageProcessorOptions) *ImageProcessor {
	maxInputBytes := options.MaxInputBytes
	if maxInputBytes <= 0 {
		maxInputBytes = defaultImageMaxInputBytes
	}
	maxPixels := options.MaxPixels
	if maxPixels <= 0 {
		maxPixels = 100_000_000
	}
	return &ImageProcessor{tempRoot: options.TempRoot, maxInputBytes: maxInputBytes, maxPixels: maxPixels, maxOutputBytes: options.MaxOutputBytes}
}

// CheckImageProcessorCapabilities verifies that libvips and the JPEG/PNG
// loaders are available. HEIF support is recorded separately so JPEG/PNG
// processing can continue on hosts that intentionally omit libheif; HEIC input
// then returns ErrImageHEIFUnsupported from Process.
func CheckImageProcessorCapabilities() error {
	imageVipsOnce.Do(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				imageVipsErr = fmt.Errorf("%w: %v", ErrImageProcessorMissing, recovered)
			}
		}()
		vips.Startup(&vips.Config{ConcurrencyLevel: 1})
		if !vips.IsTypeSupported(vips.ImageTypeJPEG) || !vips.IsTypeSupported(vips.ImageTypePNG) {
			imageVipsErr = ErrImageProcessorMissing
			return
		}
		imageHEIFOK = vips.IsTypeSupported(vips.ImageTypeHEIF)
	})
	return imageVipsErr
}

func (p *ImageProcessor) Process(ctx context.Context, inputPath, outputDir string) (*ImageProcessResult, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if err := CheckImageProcessorCapabilities(); err != nil {
		return nil, err
	}
	if p == nil {
		p = NewImageProcessor(ImageProcessorOptions{})
	}
	inputPath = strings.TrimSpace(inputPath)
	outputDir = strings.TrimSpace(outputDir)
	if inputPath == "" || outputDir == "" {
		return nil, fmt.Errorf("%w: input path or output directory is empty", ErrImageProcessFailed)
	}
	info, err := os.Stat(inputPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, fmt.Errorf("%w: invalid input file", ErrImageProcessFailed)
	}
	if info.Size() > p.maxInputBytes {
		return nil, ErrImageInputTooLarge
	}
	ext := strings.ToLower(filepath.Ext(inputPath))
	if (ext == ".heic" || ext == ".heif") && !imageHEIFOK {
		return nil, ErrImageHEIFUnsupported
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, fmt.Errorf("%w: create output directory", ErrImageProcessFailed)
	}

	workDir, err := os.MkdirTemp(p.tempRoot, "lifevault-image-")
	if err != nil {
		return nil, fmt.Errorf("%w: create temporary directory", ErrImageProcessFailed)
	}
	defer os.RemoveAll(workDir)

	thumbnailTmp := filepath.Join(workDir, "thumbnail.jpg")
	previewTmp := filepath.Join(workDir, "preview.jpg")
	if err := p.processVariant(ctx, inputPath, thumbnailTmp, thumbnailMaxSide); err != nil {
		return nil, err
	}
	if err := p.processVariant(ctx, inputPath, previewTmp, previewMaxSide); err != nil {
		return nil, err
	}

	thumbnailPath := filepath.Join(outputDir, "thumbnail.jpg")
	previewPath := filepath.Join(outputDir, "preview.jpg")
	if err := moveImageFile(thumbnailTmp, thumbnailPath); err != nil {
		return nil, err
	}
	if err := moveImageFile(previewTmp, previewPath); err != nil {
		return nil, err
	}
	return &ImageProcessResult{ThumbnailPath: thumbnailPath, PreviewPath: previewPath}, nil
}

func (p *ImageProcessor) processVariant(ctx context.Context, inputPath, outputPath string, maxSide int) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	params := vips.NewImportParams()
	params.AutoRotate.Set(true)
	img, err := vips.LoadImageFromFile(inputPath, params)
	if err != nil || img == nil {
		return fmt.Errorf("%w: decode input", ErrImageProcessFailed)
	}
	defer img.Close()
	if img.Width() > maxSide || img.Height() > maxSide {
		if err := img.Thumbnail(maxSide, maxSide, vips.InterestingNone); err != nil {
			return fmt.Errorf("%w: resize image", ErrImageProcessFailed)
		}
	}
	if img.HasAlpha() {
		if err := img.Flatten(nil); err != nil {
			return fmt.Errorf("%w: flatten alpha", ErrImageProcessFailed)
		}
	}
	jpegBytes, _, err := img.ExportJpeg(&vips.JpegExportParams{Quality: 85, StripMetadata: true})
	if err != nil {
		return fmt.Errorf("%w: encode jpeg", ErrImageProcessFailed)
	}
	if err := os.WriteFile(outputPath, jpegBytes, 0o600); err != nil {
		return fmt.Errorf("%w: write output", ErrImageProcessFailed)
	}
	return nil
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return ErrImageProcessTimeout
		}
		return err
	}
	return nil
}

func moveImageFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil || info.Size() == 0 {
		return fmt.Errorf("%w: generated output is empty", ErrImageProcessFailed)
	}
	if err := os.Remove(dst); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: replace output", ErrImageProcessFailed)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("%w: move output", ErrImageProcessFailed)
	}
	return nil
}
