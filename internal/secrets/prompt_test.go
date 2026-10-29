// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTerminalAskerPiped covers piped input answering one question per line, with the label written
// before each. It also covers the end of input failing the next question.
func TestTerminalAskerPiped(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)

	t.Cleanup(func() { _ = reader.Close() })

	_, err = writer.WriteString("first\r\nsecond")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	var out bytes.Buffer

	ask := TerminalAsker(reader, &out)

	first, err := ask("One: ")(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "first", first.Reveal())

	second, err := ask("Two: ")(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "second", second.Reveal(), "a last line without a newline still counts")

	_, err = ask("Three: ")(t.Context())
	require.ErrorIs(t, err, errNoAnswer)

	assert.Equal(t, "One: Two: Three: ", out.String())
}

// TestTerminalAskerWriteFailure covers a question that cannot be written.
func TestTerminalAskerWriteFailure(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)

	t.Cleanup(func() { _, _ = reader.Close(), writer.Close() })

	closed, err := os.CreateTemp(t.TempDir(), "out")
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	_, err = TerminalAsker(reader, closed)("Q: ")(t.Context())
	require.Error(t, err)
}
