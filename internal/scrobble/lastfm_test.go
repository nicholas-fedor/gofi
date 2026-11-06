// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestLastfmService covers what Last.fm declares: its names, its setting, its three credentials
// in the order its sender reads them, and the plays it takes, which are those with an artist and
// a title that are no stream title. Its sender needs a root it can call.
func TestLastfmService(t *testing.T) {
	t.Parallel()

	service := named(t, Lastfm)
	creds := []secrets.Secret{secrets.New("k"), secrets.New("s"), secrets.New("sk")}

	assert.Equal(t, "Last.fm", service.Label())
	assert.Equal(t, settings.Lastfm, service.Setting())
	assert.Equal(t, []string{itemLastfmKey, itemLastfmSecret, itemLastfmSession}, service.Items())
	assert.True(t, service.Takes(&angel))
	assert.False(t, service.Takes(&Track{Source: "radio", Artist: "Bonobo", Title: "Kiara", Radio: true}))
	assert.False(t, service.Takes(&Track{Source: "local", Artist: "Bonobo"}), "no title")

	_, err := service.Open(creds, http.DefaultClient)
	require.NoError(t, err)

	_, err = lastfmService{root: "ftp://last.fm"}.Open(creds, nil)
	require.Error(t, err)
}

// TestLastfmSignInRefused covers Last.fm refusing the session as a play starts, which pauses it
// until a new login. Its status says to sign in again, and a play that counts later stays queued
// without a call to Last.fm.
func TestLastfmSignInRefused(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.set(t, settings.ListenBrainzKey, "false")
	require.NoError(t, r.creds.Set(t.Context(), map[string]secrets.Secret{itemLastfmSession: secrets.New("old")}))

	d := newDispatcher(r.deps)

	d.handle(t.Context(), []event{playEvent(eventStarted, 1, time.Now())})

	statuses, err := Statuses(t.Context(), r.deps.Store, r.deps.Services)
	require.NoError(t, err)
	assert.True(t, statuses[1].Refused)

	d.handle(t.Context(), []event{counted(angel, time.Now())})
	assert.Equal(t, 1, r.queued(t, Lastfm))
	assert.Empty(t, fm.Scrobbles())
	assert.Empty(t, fm.Playing())
}
