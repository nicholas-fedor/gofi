// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"image/png"
	"math"
	"mime"
	"net/http"
	"strings"
)

// thumbSide is the width and height in pixels of every album's thumbnail.
const thumbSide = 2

// Thumb returns the thumbnail the fake serves for an album. It is a small PNG in one color that
// depends on the album's rating key, which makes each album's cover differ.
//
// Parameters:
//   - ratingKey: the album's rating key.
//
// Returns:
//   - []byte: the PNG.
func Thumb(ratingKey string) []byte {
	digest := sha256.Sum256([]byte(ratingKey))
	fill := color.NRGBA{R: digest[0], G: digest[1], B: digest[2], A: math.MaxUint8}
	img := image.NewNRGBA(image.Rect(0, 0, thumbSide, thumbSide))

	for y := range thumbSide {
		for x := range thumbSide {
			img.SetNRGBA(x, y, fill)
		}
	}

	var buf bytes.Buffer

	_ = png.Encode(&buf, img) //nolint:errcheck // Encoding into memory cannot fail.

	return buf.Bytes()
}

// serveThumb answers an item's thumbnail: an album's [Thumb], or 404 for an artist, a track or
// an item the server does not have. Like a real server, it answers 406 to a request whose Accept
// header rules out images.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - key: the item's rating key.
func (l *library) serveThumb(resp http.ResponseWriter, req *http.Request, key string) {
	if !acceptsImages(req.Header.Get("Accept")) {
		resp.WriteHeader(http.StatusNotAcceptable)

		return
	}

	found, ok := l.items[key]
	if !ok || found.item.Type != "album" {
		http.NotFound(resp, req)

		return
	}

	resp.Header().Set("Content-Type", "image/png")
	reply(resp, string(Thumb(key)))
}

// acceptsImages reports whether an Accept header allows an image, as a missing header does.
//
// Parameters:
//   - accept: the Accept header.
//
// Returns:
//   - bool: whether an image may be sent.
func acceptsImages(accept string) bool {
	if accept == "" {
		return true
	}

	for part := range strings.SplitSeq(accept, ",") {
		mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err == nil && (mediaType == "*/*" || strings.HasPrefix(mediaType, "image/")) {
			return true
		}
	}

	return false
}
