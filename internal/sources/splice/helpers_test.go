// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package splice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// errUnsatisfiable is what fakeFile fails with for a range past the end of the file.
var errUnsatisfiable = errors.New("range not satisfiable")

// fakeFile serves a file from memory by byte ranges, as a media server serves a song's original
// file, and records the ranges asked for.
type fakeFile struct {
	// contentType is the media type the file is served as.
	contentType string
	// data is the file.
	data []byte
	// asked lists the first byte of each range asked for.
	asked []int64
	// mu guards asked.
	mu sync.Mutex
	// whole makes the file come whole whatever the range, as from a server that ignores ranges.
	whole bool
}

// Fetch answers a range with the bytes asked for and a Content-Range, or the whole file.
func (f *fakeFile) Fetch(_ context.Context, first, last int64) (*http.Response, error) {
	f.mu.Lock()
	f.asked = append(f.asked, first)
	f.mu.Unlock()

	size := int64(len(f.data))
	header := http.Header{}
	header.Set("Content-Type", f.contentType)

	if f.whole {
		return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(bytes.NewReader(f.data))}, nil
	}

	if first >= size {
		return nil, errUnsatisfiable
	}

	if last < 0 || last >= size {
		last = size - 1
	}

	header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", first, last, size))

	return &http.Response{
		StatusCode: http.StatusPartialContent, Header: header,
		Body: io.NopCloser(bytes.NewReader(f.data[first : last+1])),
	}, nil
}

// requests returns the first byte of each range asked for.
func (f *fakeFile) requests() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.asked)
}

// decodeAll decodes a spliced stream with codec and returns its frames.
func decodeAll(t *testing.T, stream *sources.Stream, codec media.Codec) ([][2]float64, *audio.Decoded) {
	t.Helper()

	dec, err := audio.Decode(t.Context(), stream.Body, codec)
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	var out [][2]float64

	buf := make([][2]float64, 512)

	for {
		n, ok := dec.Stream.Stream(buf)
		out = append(out, buf[:n]...)

		if !ok || n == 0 {
			break
		}
	}

	require.NoError(t, dec.Stream.Err())

	return out, dec
}
