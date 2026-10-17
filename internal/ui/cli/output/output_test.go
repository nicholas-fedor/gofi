// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errFull is the failure of a writer with no room.
var errFull = errors.New("disk full")

// failingWriter fails every write.
type failingWriter struct{}

// Write fails.
//
// Parameters:
//   - _: the bytes, which go nowhere.
//
// Returns:
//   - int: zero.
//   - error: [errFull].
func (failingWriter) Write([]byte) (int, error) {
	return 0, errFull
}

// TestLine covers formatted text, and a failed write.
func TestLine(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	require.NoError(t, Line(&out, "Added %s.\n", "Mix"))
	assert.Equal(t, "Added Mix.\n", out.String())
	require.ErrorIs(t, Line(failingWriter{}, "x"), errFull)
}

// TestTable covers columns lined up two spaces past the widest cell, nothing written before the
// flush, and a failed write.
func TestTable(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	table := NewTable(&out)
	table.Row("Mix", "3 tracks", "9:00")
	table.Row("Longer name", "12 tracks", "1:02:03")
	assert.Empty(t, out.String())

	require.NoError(t, table.Flush())
	assert.Equal(t, "Mix          3 tracks   9:00\nLonger name  12 tracks  1:02:03\n", out.String())

	broken := NewTable(failingWriter{})
	broken.Row("a", "b")
	require.ErrorIs(t, broken.Flush(), errFull)
}
