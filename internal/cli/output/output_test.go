// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"bytes"
	"errors"
	"testing"

	"github.com/spf13/pflag"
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
//   - error: the failure of a full disk.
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

// TestLineControls covers escape sequences in the values being written to the terminal as text,
// with the newlines and tabs of the format kept.
func TestLineControls(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	require.NoError(t, Line(&out, "%s\t%s\n", "\x1b]52;c;aGk=\a", "A\u009b31mB\xff"))
	assert.Equal(t, " ]52;c;aGk= \tA 31mB\ufffd\n", out.String())
}

// TestTable covers columns lined up two spaces past the widest cell, and nothing written before the
// flush. It also covers control characters in cells replaced, and a failed write.
func TestTable(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	table := NewTable(&out)
	table.Row("Mix", "3 tracks", "9:00")
	table.Row("Longer name", "12 tracks", "1:02:03")
	assert.Empty(t, out.String())

	require.NoError(t, table.Flush())
	assert.Equal(t, "Mix          3 tracks   9:00\nLonger name  12 tracks  1:02:03\n", out.String())

	controls := NewTable(&out)
	controls.Row("a\tb", "c\nd\x1b[2J")

	out.Reset()
	require.NoError(t, controls.Flush())
	assert.Equal(t, "a b  c d [2J\n", out.String())

	broken := NewTable(failingWriter{})
	broken.Row("a", "b")
	require.ErrorIs(t, broken.Flush(), errFull)
}

// TestFlagsBind covers --json, which has no shorthand and is off by default, and whose help is the
// text the command gives.
func TestFlagsBind(t *testing.T) {
	t.Parallel()

	var flags Flags

	set := pflag.NewFlagSet("status", pflag.ContinueOnError)
	flags.Bind(set, "Print the state as JSON")

	json := set.Lookup("json")
	require.NotNil(t, json)
	assert.Empty(t, json.Shorthand)
	assert.Equal(t, "false", json.DefValue)
	assert.Equal(t, "Print the state as JSON", json.Usage)

	require.NoError(t, set.Parse([]string{"--json"}))
	assert.True(t, flags.JSON)
}
