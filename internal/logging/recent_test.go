// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRecent covers the entries kept, which are the ones from info up.
//
// Each has its time, level, message, failure, and other values in the order they were logged. The
// count changes with each entry kept.
func TestRecent(t *testing.T) {
	t.Parallel()

	recent := NewRecent()
	logger := zerolog.New(zerolog.MultiLevelWriter(io.Discard, recent)).Level(zerolog.DebugLevel).
		With().Timestamp().Logger()

	logger.Debug().Msg("left out")
	logger.Warn().Err(errors.New("connection refused")).Str("source", "plex:6").Int("tries", 3).
		Msg("could not load")

	entries, written := recent.Entries()
	require.Len(t, entries, 1)
	assert.Equal(t, 1, written)

	entry := entries[0]
	assert.Equal(t, zerolog.WarnLevel, entry.Level)
	assert.Equal(t, "could not load", entry.Message)
	assert.Equal(t, "connection refused", entry.Error)
	assert.Equal(t, []Field{{Key: "source", Value: "plex:6"}, {Key: "tries", Value: "3"}}, entry.Fields)
	assert.WithinDuration(t, time.Now(), entry.Time, time.Minute)
}

// TestRecentBound covers the 500 entries a keeper keeps, which drops the oldest first.
func TestRecentBound(t *testing.T) {
	t.Parallel()

	recent := NewRecent()
	logger := zerolog.New(recent)

	for i := range recentEntries + 3 {
		logger.Info().Int("n", i).Msg("entry")
	}

	entries, written := recent.Entries()
	require.Len(t, entries, recentEntries)
	assert.Equal(t, recentEntries+3, written)
	assert.Equal(t, []Field{{Key: "n", Value: "3"}}, entries[0].Fields)
}

// TestRecentSkips covers lines that are no entry, and entries below info written without a level,
// which a keeper leaves out without failing the write.
func TestRecentSkips(t *testing.T) {
	t.Parallel()

	recent := NewRecent()

	for _, line := range []string{"not json\n", `{"level":"debug","message":"quiet"}`, `["a"]`} {
		written, err := recent.Write([]byte(line))
		require.NoError(t, err)
		assert.Equal(t, len(line), written)
	}

	entries, _ := recent.Entries()
	assert.Empty(t, entries)

	_, err := recent.Write([]byte(`{"level":"error","flag":true,"list":[1],"none":null,"message":"m"}`))
	require.NoError(t, err)

	entries, _ = recent.Entries()
	require.Len(t, entries, 1)
	assert.Equal(t, []Field{{Key: "flag", Value: "true"}, {Key: "list", Value: "[1]"}, {Key: "none", Value: ""}},
		entries[0].Fields)
}
