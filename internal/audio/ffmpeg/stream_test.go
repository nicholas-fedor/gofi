// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLimitedWriter covers keeping only the first bytes while reporting every write as whole.
func TestLimitedWriter(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	w := &limitedWriter{w: &buf, mu: sync.Mutex{}, left: 4}

	n, err := w.Write([]byte("abcdef"))
	require.NoError(t, err)
	assert.Equal(t, 6, n)

	_, err = w.Write([]byte("gh"))
	require.NoError(t, err)
	assert.Equal(t, "abcd", buf.String())
}

// TestInputReader covers the reader that feeds ffmpeg: it passes the input through, keeps the first
// failure other than the input's end, and a nil reader has none.
func TestInputReader(t *testing.T) {
	t.Parallel()

	first, second := errors.New("first"), errors.New("second")
	r := &inputReader{err: nil, src: iotest.ErrReader(first), mu: sync.Mutex{}}

	_, err := r.Read(make([]byte, 4))
	require.ErrorIs(t, err, first)

	r.src = iotest.ErrReader(second)
	_, _ = r.Read(make([]byte, 4))
	require.ErrorIs(t, r.failure(), first, "the first failure is kept")

	ended := &inputReader{err: nil, src: strings.NewReader("ab"), mu: sync.Mutex{}}
	_, _ = io.ReadAll(ended)
	require.NoError(t, ended.failure(), "the input's end is no failure")

	var none *inputReader
	require.NoError(t, none.failure())
}
