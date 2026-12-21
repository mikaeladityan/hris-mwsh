package me

import (
	"bytes"
	"errors"
	"image/jpeg"
	"image/png"
	"mime"
	"net/http"
	"strings"
)

const mib = 1024 * 1024

// imageExt maps an allowed image type to the extension of its object key. The list is the one of the
// TypeScript API: JPEG, PNG, WebP.
var imageExt = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
}

var (
	// errImageType: the declared type is not allowed, or the first bytes show another type.
	errImageType = errors.New("me: the image type is not allowed")
	// errImageCorrupt: the type is right but the header cannot be read.
	errImageCorrupt = errors.New("me: the image cannot be read")
	// errImageDimensions: the header shows a size that decodes into too much memory.
	errImageDimensions = errors.New("me: the image is too large to decode")
)

// mediaType returns the type of a Content-Type value, lower case, without parameters.
func mediaType(value string) string {
	mt, _, err := mime.ParseMediaType(value)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(value))
	}
	return mt
}

// checkImage accepts an upload only when the declared type is allowed and the first bytes show the same
// type (http.DetectContentType): a client controls the declared type, never the bytes. It reads the
// header of a PNG or JPEG (dimensions only, no pixel decode). It returns the type.
func checkImage(declared string, data []byte) (string, error) {
	declared = mediaType(declared)
	if _, ok := imageExt[declared]; !ok {
		return "", errImageType
	}
	if mediaType(http.DetectContentType(data)) != declared {
		return "", errImageType
	}
	var err error
	switch declared {
	case "image/png":
		_, err = png.DecodeConfig(bytes.NewReader(data))
	case "image/jpeg":
		_, err = jpeg.DecodeConfig(bytes.NewReader(data))
	}
	if err != nil {
		return "", errImageCorrupt
	}
	return declared, nil
}
