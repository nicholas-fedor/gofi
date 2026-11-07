// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Errors the tests give.
var (
	// errFull is the failure of a writer with no room.
	errFull = errors.New("disk full")
	// errNeedsYes is the refusal without a terminal.
	errNeedsYes = errors.New("pass --yes")
)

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

// TestYes covers --yes answering yes.
func TestYes(t *testing.T) {
	t.Parallel()

	yes, err := Yes("Delete? ")
	require.NoError(t, err)
	assert.True(t, yes)
}

// TestTerminal covers asking without a terminal, which refuses rather than read an answer.
func TestTerminal(t *testing.T) {
	t.Parallel()

	piped, err := os.Create(filepath.Join(t.TempDir(), "answers"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = piped.Close() })

	var asked bytes.Buffer

	_, err = Terminal(piped, &asked, errNeedsYes)("Delete? ")
	require.ErrorIs(t, err, errNeedsYes)
	assert.Empty(t, asked.String(), "nothing is asked without a terminal")
}

// TestAsk covers reading an answer. The answers y and yes in any case, with spaces around them,
// are yes. Anything else, or no answer at all, is no.
func TestAsk(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]bool{
		"y\n": true, " YES \n": true, "Yes": true, "n\n": false, "\n": false, "": false, "yeah\n": false,
	} {
		var out bytes.Buffer

		got, err := Ask(strings.NewReader(input), &out, "Delete? ")
		require.NoError(t, err)
		assert.Equal(t, want, got, "%q", input)
		assert.Equal(t, "Delete? ", out.String())
	}

	_, err := Ask(strings.NewReader("y\n"), failingWriter{}, "Delete? ")
	require.ErrorIs(t, err, errFull)
}
