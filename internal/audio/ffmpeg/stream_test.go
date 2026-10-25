// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"bytes"
	"sync"
	"testing"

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
