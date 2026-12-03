package image

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/davidbyttow/govips/v2/vips"
)

// TestThumbnailQuality saves the photos of tests/photo/originales at 1080 px, as
// WebP and as JPEG with different qualities, in one folder for each format.
func TestThumbnailQuality(t *testing.T) {
	photos, err := filepath.Glob("../../tests/photo/originales/*")
	if err != nil {
		t.Fatal(err)
	}
	if len(photos) == 0 {
		t.Skip("no photos in tests/photo/originales")
	}

	
	vips.LoggingSettings(nil, vips.LogLevelError)
	if err := vips.Startup(nil); err != nil {
		t.Fatal(err)
	}
	defer vips.Shutdown()

	formats := []struct {
		suffix, extension string
		qualities         []int
		export            func(*vips.ImageRef, int) ([]byte, *vips.ImageMetadata, error)
	}{
		{"", "webp", []int{80, 90}, func(img *vips.ImageRef, quality int) ([]byte, *vips.ImageMetadata, error) {
			ep := vips.NewWebpExportParams()
			ep.Quality = quality
			return img.ExportWebp(ep)
		}},
		{"-jpeg", "jpg", []int{80, 90}, func(img *vips.ImageRef, quality int) ([]byte, *vips.ImageMetadata, error) {
			ep := vips.NewJpegExportParams()
			ep.Quality = quality
			ep.SubsampleMode = vips.VipsForeignSubsampleOff // full color resolution
			ep.OptimizeCoding = true
			return img.ExportJpeg(ep)
		}},
	}

	for _, width := range []int{1080} {
		for _, photo := range photos {
			vipsImage, err := vips.NewImageFromFile(photo)
			if err != nil {
				t.Fatal(err)
			}
			defer vipsImage.Close()

			// The same steps as GenerateThumbnailAndBlurHash.
			_ = vipsImage.AutoRotate()
			if err := vipsImage.Resize(float64(width)/float64(vipsImage.Width()), vips.KernelLanczos3); err != nil {
				t.Fatal(err)
			}

			for _, format := range formats {
				folder := strconv.Itoa(width) + format.suffix
				dir := filepath.Join("../../tests/photo", folder)
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				for _, quality := range format.qualities {
					data, _, err := format.export(vipsImage, quality)
					if err != nil {
						t.Fatal(err)
					}

					name := fmt.Sprintf("%s_q%d.%s", strings.TrimSuffix(filepath.Base(photo), filepath.Ext(photo)), quality, format.extension)
					if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
						t.Fatal(err)
					}
					t.Logf("%s/%s %dx%d: %.1f KB", folder, name, vipsImage.Width(), vipsImage.Height(), float64(len(data))/1024)
				}
			}
		}
	}
}
