// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestOpenWritesAtLevel covers that the logger writes JSON at or above its level only, to a file
// with private permissions.
func TestOpenWritesAtLevel(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.log")

	logger, closer, err := open(path, "info", nil)
	require.NoError(t, err)

	logger.Debug().Msg("hidden")
	logger.Info().Str("track", "Angel").Msg("playing")
	require.NoError(t, closer.Close())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"track":"Angel"`)
	assert.NotContains(t, string(data), "hidden")

	info, err := os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, fileMode, info)
}

// TestOpenRotatesLargeLogs covers that open moves a log over the size limit aside and starts a
// fresh one.
func TestOpenRotatesLargeLogs(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.log")
	require.NoError(t, os.WriteFile(path, bytes.Repeat([]byte("x"), maxSize+1), 0o600))

	_, closer, err := open(path, "info", nil)
	require.NoError(t, err)
	require.NoError(t, closer.Close())

	old, err := os.Stat(path + ".1")
	require.NoError(t, err)
	assert.Equal(t, int64(maxSize+1), old.Size())

	fresh, err := os.Stat(path)
	require.NoError(t, err)
	assert.Zero(t, fresh.Size())
}

// TestOpenErrors covers that open rejects an unknown level and a missing directory.
func TestOpenErrors(t *testing.T) {
	t.Parallel()

	_, _, err := open(filepath.Join(t.TempDir(), "gofi.log"), "loud", nil)
	require.Error(t, err)

	_, _, err = open(filepath.Join(t.TempDir(), "missing", "gofi.log"), "info", nil)
	require.Error(t, err)
}

// TestStart covers the log of a run.
//
// What gofi and the standard logger write goes to the file, and the recent entries keep it. Stop
// puts the standard logger back. A level that does not parse opens nothing. It changes the global
// standard logger, so it does not run in parallel.
func TestStart(t *testing.T) {
	out, flags := log.Writer(), log.Flags()
	path := filepath.Join(t.TempDir(), "gofi.log")

	recent := NewRecent()

	logger, stop, err := Start(t.Context(), path, "info", recent)
	require.NoError(t, err)

	logger.Info().Msg("starting")
	log.Print("a library line")
	require.Eventually(t, func() bool {
		data, readErr := os.ReadFile(path)

		return readErr == nil && strings.Contains(string(data), "a library line")
	}, time.Second, time.Millisecond)

	require.NoError(t, stop())
	assert.Equal(t, out, log.Writer())
	assert.Equal(t, flags, log.Flags())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "starting")

	entries, _ := recent.Entries()
	require.NotEmpty(t, entries, "the recent entries keep what the file gets")
	assert.Equal(t, "starting", entries[0].Message)

	_, none, err := Start(t.Context(), path, "loud", nil)
	require.Error(t, err)
	assert.Nil(t, none)
}
