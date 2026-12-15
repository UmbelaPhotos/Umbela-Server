package image

import (
	"fmt"
	"image"

	"github.com/davidbyttow/govips/v2/vips"
)

// apply-ai decodes without a Processor, which would quiet govips.
func init() {
	vips.LoggingSettings(nil, vips.LogLevelError)
}

// Decode decodes a photo, applies its EXIF orientation and reduces it to at
// most maxSide pixels.
func Decode(data []byte, maxSide int) (image.Image, error) {
	ref, err := vips.LoadThumbnailFromBuffer(data, maxSide, maxSide, vips.InterestingNone, vips.SizeDown, nil)
	if err != nil {
		return nil, fmt.Errorf("decoding photo: %w", err)
	}
	defer ref.Close()

	img, err := ref.ToGoImage()
	if err != nil {
		return nil, fmt.Errorf("converting photo: %w", err)
	}
	return img, nil
}
