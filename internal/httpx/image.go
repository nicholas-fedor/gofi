// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

// Image is a picture a server sent, read whole.
type Image struct {
	// Type is the media type the server sent, such as image/jpeg, or "" when it sent none.
	Type string
	// Data is the encoded picture.
	Data []byte
}

var (
	// errNotImage is returned by [ReadImage] for a response that is a document, such as an HTML
	// page or a JSON error, rather than a picture.
	errNotImage = errors.New("the server did not send an image")
	// ErrEmptyImage is returned by [ReadImage] for a response with an empty body.
	ErrEmptyImage = errors.New("the server sent an empty image")
	// errImageTooLarge is returned by [ReadImage] for a picture larger than its limit.
	errImageTooLarge = errors.New("the image is too large")
)

// ReadImage reads a picture response whole and closes its body, so the picture outlives the
// request's context. A response whose media type is neither an image type nor
// application/octet-stream is refused, because servers answer with such documents when
// something went wrong.
//
// Parameters:
//   - resp: the response, with a 2xx status.
//   - limit: the most bytes the picture may hold.
//
// Returns:
//   - Image: the picture and its media type.
//   - error: a refusal of an answer that is no picture, [ErrEmptyImage], the failure of an image
//     past the limit, or the read failure.
func ReadImage(resp *http.Response, limit int64) (Image, error) {
	defer func() { _ = resp.Body.Close() }()

	contentType := resp.Header.Get("Content-Type")

	if !pictureType(contentType) {
		return Image{}, fmt.Errorf("%w: %q", errNotImage, contentType)
	}

	if resp.ContentLength > limit {
		return Image{}, fmt.Errorf("%w: %d bytes", errImageTooLarge, resp.ContentLength)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return Image{}, fmt.Errorf("read image: %w", Redact(err))
	}

	switch {
	case len(data) == 0:
		return Image{}, ErrEmptyImage
	case int64(len(data)) > limit:
		return Image{}, fmt.Errorf("%w: over %d bytes", errImageTooLarge, limit)
	default:
		return Image{Type: contentType, Data: data}, nil
	}
}

// pictureType reports whether a Content-Type can hold a picture: an image type,
// application/octet-stream, or none at all.
//
// Parameters:
//   - contentType: the Content-Type header, parameters allowed.
//
// Returns:
//   - bool: whether the body may be a picture.
func pictureType(contentType string) bool {
	if contentType == "" {
		return true
	}

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}

	return strings.HasPrefix(mediaType, "image/") || mediaType == "application/octet-stream"
}
