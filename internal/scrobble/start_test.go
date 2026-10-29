// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"bytes"
	"context"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// openSession opens a session in a fresh data directory whose secrets live in a file that does
// not exist, so nothing reaches the OS keyring or asks for a passphrase. It is closed when the
// test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *session.Session: the session.
//   - *lockedBuffer: the log.
//   - *zerolog.Logger: the logger writing to it.
func openSession(t *testing.T) (*session.Session, *lockedBuffer, *zerolog.Logger) {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	_, err = sess.Settings.Set(t.Context(), "secrets.backend", []string{secrets.BackendFile})
	require.NoError(t, err)

	out := &lockedBuffer{buf: bytes.Buffer{}, mu: sync.Mutex{}}
	log := zerolog.New(out)

	return sess, out, &log
}

// TestStart covers starting a session's scrobbler with the secrets store startup opened. That
// store serves the scrobbler. The scrobbler runs until the subscription closes and reports to
// the feed that nothing is linked. A scrobbler whose controller takes no subscribers logs why it
// stopped.
func TestStart(t *testing.T) {
	t.Parallel()

	sess, out, log := openSession(t)
	creds := secretstest.NewMemory()
	ctrl := &controller{states: make(chan playback.State), err: nil}
	feed := NewFeed()

	run := Start(t.Context(), ctrl, sess, creds, source.NewRegistry(), DefaultEndpoints(), feed, log)
	close(ctrl.states)
	run()

	select {
	case report := <-feed.Reports():
		require.Len(t, report.Services, 2)
		assert.False(t, report.Services[0].Linked || report.Services[1].Linked, "nothing is linked")
	default:
		require.Fail(t, "the scrobbler reported nothing")
	}

	opened, err := sessionSecrets(t.Context(), sess, creds, log)(t.Context())
	require.NoError(t, err)
	assert.Same(t, creds, opened)

	Start(t.Context(), &controller{states: nil, err: errSubscribe}, sess, creds, source.NewRegistry(), DefaultEndpoints(), nil, log)()
	assert.Contains(t, out.String(), "scrobbling stopped")
}

// TestStartSecrets covers a session whose startup opened no secrets store. With nothing linked,
// the store is left for later and nothing is logged. With a service linked, the store is opened
// at once, so its failure is logged then. Either way, a later open never asks for anything and
// fails closed.
func TestStartSecrets(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	sess, out, log := openSession(t)

	_, err := sessionSecrets(ctx, sess, nil, log)(ctx)
	require.ErrorIs(t, err, secrets.ErrNoFile)
	assert.Empty(t, out.String(), "nothing linked leaves the store alone")

	require.NoError(t, LinkListenBrainz(ctx, sess.Store, secretstest.NewMemory(), secrets.New(lbToken), lbUser))

	later := sessionSecrets(ctx, sess, nil, log)
	assert.Contains(t, out.String(), "scrobbling to ListenBrainz and Last.fm is off")
	assert.Contains(t, out.String(), secrets.ErrNoFile.Error())

	_, err = later(context.WithoutCancel(ctx))
	require.ErrorIs(t, err, secrets.ErrNoFile)
}
