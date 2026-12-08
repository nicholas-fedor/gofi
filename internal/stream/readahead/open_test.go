// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package readahead

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errShape is the failure of a shaping function that cannot read the body.
var errShape = errors.New("no frame")

// TestOpen covers a file read ahead through a connection that drops partway, resumed from the
// first byte that did not arrive, ending with a bare io.EOF.
func TestOpen(t *testing.T) {
	t.Parallel()

	refetch := func(_ context.Context, at int64) (*http.Response, error) {
		return partialResponse(int(at), dropped(int(at), len(file), nil)), nil
	}

	reader := Open(t.Context(), dropped(0, 10, errDropped), Resume{Refetch: refetch, Start: 0}, 0)
	t.Cleanup(func() { _ = reader.Close() })

	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, file, got)
}

// TestOpenShaped covers these cases:
//   - a resumed body read through the function that reshapes it, here one that puts a header in
//     front of a range that starts partway.
//   - a function that fails, which closes the body.
func TestOpenShaped(t *testing.T) {
	t.Parallel()

	header := []byte("head")
	prefix := func(resumed io.Reader) (io.Reader, error) {
		return io.MultiReader(bytes.NewReader(header), resumed), nil
	}

	refetch := func(context.Context, int64) (*http.Response, error) { return nil, errDropped }

	reader, err := OpenShaped(t.Context(), dropped(5, len(file), nil), Resume{Refetch: refetch, Start: 5}, 0, prefix)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, append(bytes.Clone(header), file[5:]...), got)

	body := dropped(0, len(file), nil)
	failing := func(io.Reader) (io.Reader, error) { return nil, errShape }

	_, err = OpenShaped(t.Context(), body, Resume{Refetch: refetch, Start: 0}, 0, failing)
	require.ErrorIs(t, err, errShape)
	assert.True(t, body.closed, "a failed shape closes the body")
}
