// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlptest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAnswerRunOutsideTheFake covers the test binary started as itself, which answers no run.
func TestAnswerRunOutsideTheFake(t *testing.T) {
	t.Parallel()

	_, faking := AnswerRun()
	assert.False(t, faking)
}

// TestRunRefuses covers a configuration the fake cannot read, which exits 3, and a run that matches
// no rule, which exits 2.
func TestRunRefuses(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 3, run(filepath.Join(t.TempDir(), "missing.json"), "yt-dlp", nil))

	yt := New(t, Rule{Match: "--version", Stdout: "2026.08.19"})
	assert.Equal(t, 2, run(yt.path, "yt-dlp", []string{"--print", "id"}))
}

// TestCountRun covers the run counter counting from 1, counting nothing without a file, and a
// counter file whose text is not a number.
func TestCountRun(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "count")

	first, err := countRun(path)
	require.NoError(t, err)
	assert.Equal(t, 1, first)

	second, err := countRun(path)
	require.NoError(t, err)
	assert.Equal(t, 2, second)

	uncounted, err := countRun("")
	require.NoError(t, err)
	assert.Equal(t, 1, uncounted)

	require.NoError(t, os.WriteFile(path, []byte("many"), filePerm))

	_, err = countRun(path)
	require.Error(t, err)
}
