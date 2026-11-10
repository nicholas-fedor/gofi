// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"bytes"
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestLogout covers logging out. The credentials and the waiting plays go, and the status says
// not linked. A service gofi does not know is refused before the store opens.
func TestLogout(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{lbToken}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.NoError(t, login(ctx, &out, sess, service(t, opts, scrobble.ListenBrainz), opts))
	require.NoError(t, sess.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO scrobble_queue (service, played_at, next_try) VALUES ('listenbrainz', 1, 1)`)

		return err
	}))

	out.Reset()
	require.NoError(t, logout(ctx, &out, sess, scrobble.ListenBrainz, opts))
	assert.Equal(t, "Logged out of listenbrainz.\n", out.String())
	assert.Empty(t, creds.Items())

	statuses, err := scrobble.Statuses(ctx, sess.Store, servicesAt(listenbrainz.DefaultURL, lastfm.DefaultURL))
	require.NoError(t, err)
	assert.Equal(t, scrobble.Status{Setting: settings.ListenBrainz, Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}, statuses[0])

	opts.secrets = func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	require.ErrorIs(t, logout(ctx, &out, sess, "spotify", opts), scrobble.ErrUnknownService)
	require.ErrorIs(t, logout(ctx, &out, sess, scrobble.Lastfm, opts), secrets.ErrUnavailable)
}
