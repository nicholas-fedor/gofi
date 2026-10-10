// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/podcast"
)

// TestRegisterPodcasts covers readying the podcasts at startup: the source registers, a row that
// still holds a private feed's address moves to the secrets store startup opened, the log counts
// it without the address, and without private podcasts no store is opened or asked for.
func TestRegisterPodcasts(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	token := "tok-55c0e1d7a2"

	sess, err := session.Open(ctx, t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	var logged bytes.Buffer

	log := zerolog.New(&logged)
	registry := sources.NewRegistry()

	_, creds := registerPodcasts(ctx, sess, registry, nil, &log)
	assert.Nil(t, creds, "no private podcast, so no store opened")
	assert.Empty(t, logged.String())

	require.NoError(t, sess.Store.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `INSERT INTO podcasts (feed_url, title, added) VALUES (?, 'Legacy', 1)`,
			"https://feeds.example/show?auth="+token)

		return execErr
	}))

	memory := secretstest.NewMemory()

	_, creds = registerPodcasts(ctx, sess, registry, memory, &log)
	assert.Equal(t, memory, creds)
	assert.Len(t, memory.Items(), 1)
	assert.Contains(t, logged.String(), "moved the private podcast feeds to the secrets store")
	assert.NotContains(t, logged.String(), token)

	all, err := podcasts.List(ctx, sess.Store)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.True(t, all[0].Private)

	item := playback.Item{Source: podcast.Name, Ref: "1"}
	assert.True(t, registry.Reopens(&item), "the podcast source is registered")
}

// TestDesktopStopped covers the log line of a desktop integration that ends: none for a clean
// stop, Info for a session without a bus, and Warn for any other failure.
func TestDesktopStopped(t *testing.T) {
	t.Parallel()

	// tests lists each result with the log level it gives, or "" for no line.
	tests := []struct {
		err   error
		name  string
		level string
	}{
		{name: "clean stop", err: nil, level: ""},
		{name: "no bus", err: fmt.Errorf("media controls: %w", sessionbus.ErrUnreachable), level: "info"},
		{name: "failure", err: errors.New("export failed"), level: "warn"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			log := zerolog.New(&buf)
			desktopStopped(&log, "media controls", tt.err)

			if tt.level == "" {
				assert.Empty(t, buf.String())

				return
			}

			assert.Contains(t, buf.String(), `"level":"`+tt.level+`"`)
			assert.Contains(t, buf.String(), `"integration":"media controls"`)
		})
	}
}
