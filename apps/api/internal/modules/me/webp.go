package me

import (
	"bytes"
	"image"

	"github.com/kolesa-team/go-webp/v2/encoder"
	gowebp "github.com/kolesa-team/go-webp/v2/webp"
)

// The WebP encoders of the upload path. The decoder stays golang.org/x/image/webp (reencode.go). The
// encoder writes the image chunks only: the input is an image.Image that holds pixels, and the options
// name no metadata field, so no source metadata reaches the output (BR4).

const (
	// webpQuality is the lossy quality of the photo (BR6). It is the number of the old JPEG output.
	webpQuality = 80
	// webpLosslessLevel is the lossless level of the signature, 0 (fastest) to 9 (smallest). Level 6 is
	// method 4 and quality 75: the default of libwebp (encoder/options.go, losslessPresets).
	webpLosslessLevel = 6
)

// encodeWebPLossy encodes img as lossy WebP. The caller flattens an image with alpha first.
func encodeWebPLossy(img image.Image, quality float32) ([]byte, error) {
	options, err := encoder.NewLossyEncoderOptions(encoder.PresetDefault, quality)
	if err != nil {
		return nil, err
	}
	return encodeWebP(img, options)
}

// encodeWebPLossless encodes img as lossless WebP. It keeps the alpha channel and the color of every
// visible pixel. The color under a fully transparent pixel is not kept (the Exact option is off): it is
// not visible.
func encodeWebPLossless(img image.Image) ([]byte, error) {
	options, err := encoder.NewLosslessEncoderOptions(encoder.PresetDefault, webpLosslessLevel)
	if err != nil {
		return nil, err
	}
	return encodeWebP(img, options)
}

func encodeWebP(img image.Image, options *encoder.Options) ([]byte, error) {
	var buf bytes.Buffer
	if err := gowebp.Encode(&buf, img, options); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
