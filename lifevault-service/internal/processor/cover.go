package processor

import (
	"context"
	"fmt"
	"github.com/davidbyttow/govips/v2/vips"
	"math"
	"os"
	"path/filepath"
	"time"
)

// ProcessCover preserves the input and writes only a normalized list image.
func (p *ImageProcessor) ProcessCover(ctx context.Context, input, output string) (string, error) {
	if err := contextError(ctx); err != nil {
		return "", err
	}
	if err := CheckImageProcessorCapabilities(); err != nil {
		return "", err
	}
	if p == nil {
		p = NewImageProcessor(ImageProcessorOptions{})
	}
	stat, err := os.Stat(input)
	if err != nil {
		return "", err
	}
	if !stat.Mode().IsRegular() || stat.Size() <= 0 || stat.Size() > p.maxInputBytes {
		return "", ErrImageInputTooLarge
	}
	params := vips.NewImportParams()
	params.AutoRotate.Set(true)
	img, err := vips.LoadImageFromFile(input, params)
	if err != nil {
		return "", fmt.Errorf("%w: decode", ErrImageProcessFailed)
	}
	defer func() {
		if img != nil {
			img.Close()
		}
	}()
	pixels := int64(img.Width()) * int64(img.Height())
	if pixels > p.maxPixels {
		return "", ErrImageInputTooLarge
	}
	if img.Format() == vips.ImageTypeJPEG && img.Width() > 480 && img.Height() > 480 {
		img.Close()
		img, err = loadCoverThumbnail(input)
		if err != nil {
			return "", err
		}
	} else {
		scale := math.Max(480/float64(img.Width()), 480/float64(img.Height()))
		if err := img.Resize(scale, vips.KernelLanczos3); err != nil {
			return "", err
		}
		if err := img.ExtractArea((img.Width()-480)/2, (img.Height()-480)/2, 480, 480); err != nil {
			return "", err
		}
	}
	if img.Width() != 480 || img.Height() != 480 {
		return "", fmt.Errorf("%w: invalid thumbnail dimensions", ErrImageProcessFailed)
	}
	if err := contextError(ctx); err != nil {
		return "", err
	}
	if img.HasAlpha() {
		if err := img.Flatten(&vips.Color{R: 255, G: 255, B: 255}); err != nil {
			return "", err
		}
	}
	data, _, err := img.ExportJpeg(&vips.JpegExportParams{Quality: 80, StripMetadata: true})
	if err != nil {
		return "", err
	}
	if err := contextError(ctx); err != nil {
		return "", err
	}
	if p.maxOutputBytes > 0 && int64(len(data)) > p.maxOutputBytes {
		return "", ErrImageInputTooLarge
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		return "", err
	}
	target := filepath.Join(output, "thumbnail.jpg")
	if err := os.WriteFile(target, data, 0600); err != nil {
		return "", err
	}
	return target, nil
}

// Loading the final dimensions from the file lets libvips use decoder-level
// shrink for large JPEGs instead of building a full-resolution resize graph.
func loadCoverThumbnail(input string) (*vips.ImageRef, error) {
	params := vips.NewImportParams()
	params.AutoRotate.Set(true)
	img, err := vips.LoadThumbnailFromFile(input, 480, 480, vips.InterestingCentre, vips.SizeBoth, params)
	if err != nil {
		return nil, fmt.Errorf("%w: thumbnail", ErrImageProcessFailed)
	}
	return img, nil
}

func (p *VideoProcessor) ProcessCover(ctx context.Context, input, output string) (string, error) {
	if p == nil {
		p = NewVideoProcessor(VideoProcessorOptions{})
	}
	if err := p.ensureDependencies(); err != nil {
		return "", err
	}
	if err := ensureRegularFile(input); err != nil {
		return "", err
	}
	duration, err := p.probeDuration(ctx, input)
	if err != nil {
		return "", err
	}
	if duration > p.maxDuration {
		return "", ErrVideoDurationExceeded
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		return "", err
	}
	frame := filepath.Join(output, "frame.png")
	defer os.Remove(frame)
	offsets := []string{"2", "0"}
	if duration < 2*time.Second {
		offsets = []string{"0"}
	}
	var frameErr error
	for _, offset := range offsets {
		frameErr = p.runFFmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-ss", offset, "-i", input, "-frames:v", "1", "-vf", "scale=480:480:force_original_aspect_ratio=increase,crop=480:480", "-an", "-fs", "1048576", frame})
		if frameErr == nil {
			frameErr = ensureRegularFile(frame)
		}
		if frameErr == nil {
			break
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	if frameErr != nil {
		return "", frameErr
	}
	thumbnail, err := NewImageProcessor(ImageProcessorOptions{MaxOutputBytes: p.maxOutputBytes}).ProcessCover(ctx, frame, output)
	if err != nil {
		return "", err
	}
	cover := filepath.Join(output, "cover.jpg")
	if err := os.Rename(thumbnail, cover); err != nil {
		return "", err
	}
	return cover, nil
}
