package me

import (
	"errors"
	"io"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// imageRules are the limits and the messages of one image upload route.
type imageRules struct {
	// maxBody is the limit of the multipart body. The BodyLimit middleware of the route enforces it.
	maxBody int64
	// maxFile is the limit of the image itself.
	maxFile int64
	// missing is the 422 message when the form has no file in the field "file".
	missing string
	// badType is the 422 message when the image type is not allowed.
	badType string
	// tooLarge is the 413 message when the image is over maxFile.
	tooLarge string
	// dimensions is the 422 message when the image size needs too much memory to decode.
	dimensions string
	// maxSide is the side of the square the stored image fits inside.
	maxSide int
	// output is the format of the stored image.
	output outputFormat
}

// imageFile is an accepted upload.
type imageFile struct {
	data        []byte
	contentType string
	ext         string
}

// readImage reads the field "file" of a multipart request and checks it. The order is the one of the
// TypeScript API: the declared type, then the size, then the content. The body is already capped by
// the BodyLimit middleware; ParseMultipartForm keeps it in memory.
func readImage(r *http.Request, rules imageRules) (imageFile, error) {
	if err := r.ParseMultipartForm(rules.maxBody + mib); err != nil { //nolint:gosec // BodyLimit caps the body before this call
		var appErr *httpx.AppError
		if errors.As(err, &appErr) {
			return imageFile{}, appErr
		}
		return imageFile{}, httpx.Validation(rules.missing, nil)
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	headers := r.MultipartForm.File["file"]
	if len(headers) == 0 {
		return imageFile{}, httpx.Validation(rules.missing, nil)
	}
	fh := headers[0]

	declared := mediaType(fh.Header.Get("Content-Type"))
	if _, ok := imageExt[declared]; !ok {
		return imageFile{}, httpx.Validation(rules.badType, nil)
	}
	if fh.Size > rules.maxFile {
		return imageFile{}, &httpx.AppError{Status: http.StatusRequestEntityTooLarge, Class: "AppError", Code: "IMAGE_TOO_LARGE", Message: rules.tooLarge}
	}
	f, err := fh.Open()
	if err != nil {
		return imageFile{}, httpx.Validation(rules.missing, nil)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, rules.maxFile+1))
	if err != nil {
		return imageFile{}, httpx.Validation(rules.missing, nil)
	}
	contentType, err := checkImage(declared, data)
	if err == nil {
		// Decode and encode again: the stored bytes never hold the metadata of the source.
		data, err = reencode(r.Context(), data, contentType, rules.maxSide, rules.output)
	}
	switch {
	case errors.Is(err, errImageType):
		return imageFile{}, httpx.Validation(rules.badType, nil)
	case errors.Is(err, errImageDimensions):
		return imageFile{}, httpx.Validation(rules.dimensions, nil)
	case errors.Is(err, errImageCorrupt):
		return imageFile{}, &httpx.AppError{Status: http.StatusInternalServerError, Class: "ImageProcessError", Code: "IMAGE_PROCESS_ERROR", Message: "Image processing failed"}
	case err != nil:
		return imageFile{}, err
	}
	return imageFile{data: data, contentType: rules.output.contentType, ext: rules.output.ext}, nil
}
