// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRangeHeader covers a bounded range and one that runs to the end of the file.
func TestRangeHeader(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "bytes=0-65535", RangeHeader(0, 65535))
	assert.Equal(t, "bytes=1000-", RangeHeader(1000, -1))
}

// TestPartial covers telling whether a response has the bytes asked for. A whole file sent in place
// of a range does not, and neither does a range that starts elsewhere or one with garbled headers.
func TestPartial(t *testing.T) {
	t.Parallel()

	// tests lists each response and what it means.
	tests := []struct {
		// name names the case.
		name string
		// status is the response status.
		status int
		// contentRange is the Content-Range header.
		contentRange string
		// first is the first byte asked for.
		first int64
		// size is the file size the response gives.
		size int64
		// ok reports whether the response has the bytes asked for.
		ok bool
	}{
		{name: "range", status: http.StatusPartialContent, contentRange: "bytes 100-199/1000", first: 100, size: 1000, ok: true},
		{name: "unknown size", status: http.StatusPartialContent, contentRange: "bytes 0-9/*", first: 0, size: -1, ok: true},
		{name: "whole file", status: http.StatusOK, contentRange: "", first: 100},
		{name: "other start", status: http.StatusPartialContent, contentRange: "bytes 0-199/1000", first: 100},
		{name: "other unit", status: http.StatusPartialContent, contentRange: "items 100-199/1000", first: 100},
		{name: "no size", status: http.StatusPartialContent, contentRange: "bytes 100-199", first: 100},
		{name: "bad size", status: http.StatusPartialContent, contentRange: "bytes 100-199/x", first: 100},
		{name: "size before start", status: http.StatusPartialContent, contentRange: "bytes 100-199/50", first: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp := &http.Response{StatusCode: tt.status, Header: http.Header{}}
			resp.Header.Set("Content-Range", tt.contentRange)

			size, err := Partial(resp, tt.first)
			if !tt.ok {
				require.ErrorIs(t, err, ErrNoRanges)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.size, size)
		})
	}
}
