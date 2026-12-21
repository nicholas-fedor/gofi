// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// closeTracker is a response body that records whether it was closed.
type closeTracker struct {
	// Reader is the body's content.
	io.Reader

	// closed records a call to Close.
	closed bool
}

// errRead is the failure of a body that cannot be read.
var errRead = errors.New("connection reset")

// Close records the call.
//
// Returns:
//   - error: nil.
func (c *closeTracker) Close() error {
	c.closed = true

	return nil
}

// imageResponse returns a response with the media type, declared length, and body.
//
// Parameters:
//   - contentType: the Content-Type header, or "" for none.
//   - length: the declared Content-Length, or -1 when unknown.
//   - body: the body.
//
// Returns:
//   - *http.Response: the response.
//   - *closeTracker: the body, which records its closing.
func imageResponse(contentType string, length int64, body io.Reader) (*http.Response, *closeTracker) {
	tracked := &closeTracker{Reader: body, closed: false}
	header := http.Header{}

	if contentType != "" {
		header.Set("Content-Type", contentType)
	}

	return &http.Response{StatusCode: http.StatusOK, Header: header, ContentLength: length, Body: tracked}, tracked
}

// TestReadImage covers the media types a picture may come with and the size limit by the declared
// length and by the bytes read. It also covers empty and failing bodies, and that the body is
// always closed.
func TestReadImage(t *testing.T) {
	t.Parallel()

	const limit = 8

	tests := []struct {
		// body is what the server sends.
		body io.Reader
		// wantErr is the failure, or nil.
		wantErr error
		// name describes the case.
		name string
		// contentType is the Content-Type header.
		contentType string
		// want is the picture's bytes on success.
		want string
		// length is the declared Content-Length.
		length int64
	}{
		{
			name: "png", contentType: "image/png", length: 4, body: strings.NewReader("\x89PNG"),
			want: "\x89PNG", wantErr: nil,
		},
		{
			name: "octet stream", contentType: "application/octet-stream", length: -1,
			body: strings.NewReader("jpeg"), want: "jpeg", wantErr: nil,
		},
		{name: "no type", contentType: "", length: -1, body: strings.NewReader("webp"), want: "webp", wantErr: nil},
		{
			name: "at the limit", contentType: "image/jpeg", length: -1, body: strings.NewReader("12345678"),
			want: "12345678", wantErr: nil,
		},
		{
			name: "html", contentType: "text/html; charset=utf-8", length: -1, body: strings.NewReader("<p>"),
			want: "", wantErr: errNotImage,
		},
		{
			name: "broken type", contentType: "image/;;", length: -1, body: strings.NewReader("x"),
			want: "", wantErr: errNotImage,
		},
		{
			name: "empty", contentType: "image/png", length: 0, body: strings.NewReader(""),
			want: "", wantErr: ErrEmptyImage,
		},
		{
			name: "declared too large", contentType: "image/png", length: 9, body: strings.NewReader("x"),
			want: "", wantErr: errImageTooLarge,
		},
		{
			name: "read too large", contentType: "image/png", length: -1, body: strings.NewReader("123456789"),
			want: "", wantErr: errImageTooLarge,
		},
		{
			name: "read failure", contentType: "image/png", length: -1, body: iotest.ErrReader(errRead),
			want: "", wantErr: errRead,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, body := imageResponse(tt.contentType, tt.length, tt.body) //nolint:bodyclose // ReadImage closes the body, as the test checks.

			img, err := ReadImage(resp, limit)

			assert.True(t, body.closed, "the body is closed")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, Image{Type: "", Data: nil}, img)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, Image{Type: tt.contentType, Data: []byte(tt.want)}, img)
		})
	}
}
