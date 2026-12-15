package image

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	blurhash "github.com/buckket/go-blurhash"
	"github.com/davidbyttow/govips/v2/vips"
	"github.com/rwcarlsen/goexif/exif"
	"golang.org/x/image/webp"
)

type Format string

const (
	FormatJPEG Format = "jpeg"
	FormatWEBP Format = "webp"
)

// ProcessResult has the result of processing an image.
type ProcessResult struct {
	Inter    []byte // JPEG of 1080
	Thumb    []byte // WEBP thumbnail
	Blurhash string // Blurhash string
	Width    int    // Original width of the image
	Height   int    // Original height of the image
}

// The processor saves the configuration of Govips, so it only starts once.
type Processor struct {
	thumbWidth  int // Target width in pixels
	thumbHeight int // Target height (0 = proportional to width)
	interWidth  int // Intermediate photo of 1080
	interHeight int
}

type EXIFData struct {
	Title       string
	Description string
	CapturedAt  int64
	Latitude    float64
	Longitude   float64
	Artist      string
}

type GoogleMetadata struct {
	Title          string `json:"title"`
	Description    string `json:"description"`
	PhotoTakenTime struct {
		Timestamp string `json:"timestamp"` // Google saves it like "1619998800"
		Formatted string `json:"formatted"`
	} `json:"photoTakenTime"`
	GeoData struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"geoData"`
}

// NewProcessor initializes Govips
func NewProcessor(thumbWidth int, thumbHeight int, interWidth int, interHeight int) (*Processor, error) {
	vips.LoggingSettings(nil, vips.LogLevelError)
	err := vips.Startup(nil)
	if err != nil {
		return nil, fmt.Errorf("starting new process of govips %w", err)
	}
	return &Processor{
		thumbWidth:  thumbWidth,
		thumbHeight: thumbHeight,
		interWidth:  interWidth,
		interHeight: interHeight,
	}, nil
}

// Shutdown cleans the resources of govips. Use with defer after initializing.
func (p *Processor) Shutdown() {
	vips.Shutdown()
}

func (p *Processor) GenerateImageVersions(imageBytes []byte) (*ProcessResult, error) {
	vipsImage, err := vips.NewImageFromBuffer(imageBytes)
	if err != nil {
		return nil, fmt.Errorf("opening image with govips: %w", err)
	}
	defer vipsImage.Close()

	_ = vipsImage.AutoRotate()

	// original dimensions
	originalWidth := vipsImage.Width()
	originalHeight := vipsImage.Height()

	imageBlurhash, err := GenerateBlurhash(vipsImage, originalWidth)
	if err != nil {
		return nil, fmt.Errorf("generating blurhash: %w", err)
	}

	// Reducing the image with Lanczos3 algorithm
	// First to 1080
	scale := float64(p.interWidth) / float64(originalWidth)
	inter, err := p.GenerateImage(vipsImage, scale, 80, FormatJPEG)
	if err != nil {
		return nil, fmt.Errorf("generating intermediate version: %w", err)
	}

	scale = float64(p.thumbWidth) / float64(p.interWidth)
	thumb, err := p.GenerateImage(vipsImage, scale, 50, FormatWEBP)
	if err != nil {
		return nil, fmt.Errorf("generating thumnail version: %w", err)
	}

	return &ProcessResult{
		Inter:    inter,
		Thumb:    thumb,
		Blurhash: imageBlurhash,
		Width:    originalWidth,
		Height:   originalHeight,
	}, nil
}

func (p *Processor) GenerateImage(vipsImage *vips.ImageRef, scale float64, quality int, format Format) ([]byte, error) {
	if err := vipsImage.Resize(scale, vips.KernelLanczos3); err != nil {
		return nil, fmt.Errorf("scaling: %w", err)
	}

	var (
		imgBytes []byte
		err      error
	)

	switch format {
	case FormatWEBP:
		ep := vips.NewWebpExportParams()
		ep.Quality = quality
		ep.StripMetadata = true
		imgBytes, _, err = vipsImage.ExportWebp(ep)

	case FormatJPEG:
		ep := vips.NewJpegExportParams()
		ep.Quality = quality
		ep.StripMetadata = true
		imgBytes, _, err = vipsImage.ExportJpeg(ep)

	default:
		return nil, fmt.Errorf("unsupported image format: %v", format)
	}

	if err != nil {
		return nil, fmt.Errorf("exporting image (%v): %w", format, err)
	}

	return imgBytes, nil
}

func GenerateBlurhash(vipsImage *vips.ImageRef, originalWidth int) (string, error) {
	blurImg, err := vipsImage.Copy()
	if err != nil {
		return "", fmt.Errorf("copying vips image for blurhash: %w", err)
	}
	defer blurImg.Close() // Se libera en CGO inmediatamente al salir de la función

	blurScale := 32.0 / float64(originalWidth)
	if err := blurImg.Resize(blurScale, vips.KernelNearest); err != nil {
		return "", fmt.Errorf("resizing image for blurhash: %w", err)
	}

	ep := vips.NewWebpExportParams()
	blurWebpBytes, _, err := blurImg.ExportWebp(ep)
	if err != nil {
		return "", fmt.Errorf("exporting webp buffer for blurhash: %w", err)
	}

	goImg, err := webp.Decode(bytes.NewReader(blurWebpBytes))
	if err != nil {
		return "", fmt.Errorf("decoding webp buffer for blurhash: %w", err)
	}

	bh, err := blurhash.Encode(4, 3, goImg)
	if err != nil {
		return "", fmt.Errorf("encoding blurhash: %w", err)
	}

	return bh, nil
}

func ExtractEXIF(srcPath string) (*EXIFData, error) {
	f, err := os.Open(srcPath)
	if err != nil {
		return nil, fmt.Errorf("couldn't open the file: %w", err)
	}
	defer f.Close()

	capturedAt := time.Now().Unix()
	if info, err := f.Stat(); err == nil {
		capturedAt = info.ModTime().Unix()
	}

	imageMetadata := &EXIFData{
		Title:      filepath.Base(srcPath),
		CapturedAt: capturedAt,
	}

	x, err := exif.Decode(f)
	if err != nil {
		if info, statErr := f.Stat(); statErr == nil {
			imageMetadata.CapturedAt = info.ModTime().Unix()
		} else {
			imageMetadata.CapturedAt = time.Now().Unix()
		}
		return imageMetadata, nil
	}

	if lat, lon, err := x.LatLong(); err == nil {
		imageMetadata.Latitude = lat
		imageMetadata.Longitude = lon
	}

	if capturedAt, err := x.DateTime(); err == nil && !capturedAt.IsZero() {
		imageMetadata.CapturedAt = capturedAt.Unix()
	} else if info, err := f.Stat(); err == nil {
		imageMetadata.CapturedAt = info.ModTime().Unix()
	} else {
		imageMetadata.CapturedAt = time.Now().Unix()
	}

	if descTag, err := x.Get(exif.ImageDescription); err == nil {
		if val, err := descTag.StringVal(); err == nil {
			imageMetadata.Description = val
		}
	}

	if artistTag, err := x.Get(exif.Artist); err == nil {
		if val, err := artistTag.StringVal(); err == nil {
			imageMetadata.Artist = val
		}
	}

	return imageMetadata, nil
}

// This only works with Google Takout's json format
func ProcessMetadataJSON(srcPath string) (*EXIFData, error) {
	imageMetadata := &EXIFData{}

	f, err := os.Open(srcPath)
	if err != nil {
		return nil, fmt.Errorf("openning the json file: %w", err)
	}
	defer f.Close()

	var jsonMetadata GoogleMetadata

	err = json.NewDecoder(f).Decode(&jsonMetadata)

	if err != nil {
		fmt.Printf("Warning: Could not decode JSON: %s: %v\n", srcPath, err)
		return imageMetadata, nil
	}

	timestamp, err := strconv.ParseInt(jsonMetadata.PhotoTakenTime.Timestamp, 10, 64)

	if err != nil {
		timestamp = time.Now().Unix()
	}

	imageMetadata.Title = jsonMetadata.Title
	imageMetadata.Description = jsonMetadata.Description
	imageMetadata.CapturedAt = timestamp
	imageMetadata.Latitude = jsonMetadata.GeoData.Latitude
	imageMetadata.Longitude = jsonMetadata.GeoData.Longitude
	imageMetadata.Artist = "user"

	return imageMetadata, nil
}

// {
// 	Title       string
// 	Description string
// 	CapturedAt  int64
// 	Latitude    float64
// 	Longitude   float64
// 	Artist      string
// }
