// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"bytes"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
)

// TestStatusSettings covers the status of services turned off, and of plays waiting for the
// servers.
func TestStatusSettings(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: nil, asked: nil}
	sess := fixture(t, term).sess
	ctx := t.Context()

	_, err := sess.Settings.Set(ctx, "scrobble.lastfm", []string{"false"})
	require.NoError(t, err)
	require.NoError(t, sess.Store.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx,
			`INSERT INTO scrobble_queue (service, played_at, next_try) VALUES ('subsonic:3', 1, 1)`)

		return execErr
	}))

	var out bytes.Buffer
	require.NoError(t, showStatus(ctx, &out, sess, servicesAt(listenbrainz.DefaultURL, lastfm.DefaultURL)))
	assert.Equal(t, "listenbrainz  not linked                 on   0 queued\n"+
		"lastfm        not linked                 off  0 queued\n"+
		"servers       each server's own sign-in  on   1 queued\n", out.String())
}

// TestStatusRefused covers a service that refused the sign-in, whose status asks to sign in again
// as its account.
func TestStatusRefused(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: nil, asked: nil}
	sess := fixture(t, term).sess
	ctx := t.Context()

	require.NoError(t, sess.Store.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx,
			`INSERT INTO scrobble_links (service, username, linked, refused) VALUES ('lastfm', 'nick', 1, 2)`)

		return execErr
	}))

	var out bytes.Buffer
	require.NoError(t, showStatus(ctx, &out, sess, servicesAt(listenbrainz.DefaultURL, lastfm.DefaultURL)))
	assert.Contains(t, out.String(), "lastfm        sign in again as nick")
}

// TestWriteFailures covers output that cannot be written, and a status whose database is
// closed.
func TestWriteFailures(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{lbToken}, asked: nil}
	w := fixture(t, term)
	sess, opts := w.sess, w.opts
	ctx := t.Context()

	require.ErrorIs(t, login(ctx, failingWriter{}, sess, service(t, opts, scrobble.ListenBrainz), opts), errWrite)
	require.ErrorIs(t, showStatus(ctx, failingWriter{}, sess, servicesAt(listenbrainz.DefaultURL, lastfm.DefaultURL)), errWrite)
	require.ErrorIs(t, logout(ctx, failingWriter{}, sess, scrobble.ListenBrainz, opts), errWrite)

	require.NoError(t, sess.Store.Close())

	var out bytes.Buffer
	require.Error(t, showStatus(ctx, &out, sess, servicesAt(listenbrainz.DefaultURL, lastfm.DefaultURL)))
}
