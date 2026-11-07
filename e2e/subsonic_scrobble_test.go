// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// TestSubsonicScrobbles covers the fake's scrobble calls through gofi's own Subsonic client. A
// song playing now and a counted play are each recorded, the play with when it started. A song
// the server does not hold is not found, and nothing is recorded for it.
func TestSubsonicScrobbles(t *testing.T) {
	t.Parallel()

	server := NewSubsonic(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	client := fakeClient(t, server)
	started := time.UnixMilli(time.Now().Add(-time.Minute).UnixMilli())

	require.NoError(t, client.NowPlaying(t.Context(), "so-0-1"))
	require.NoError(t, client.Scrobble(t.Context(), "so-0-1", started))
	require.ErrorIs(t, client.Scrobble(t.Context(), "so-9-0", started), subsonic.ErrNotFound)

	assert.Equal(t, []Scrobble{
		{At: time.Time{}, ID: "so-0-1", Submission: false},
		{At: started, ID: "so-0-1", Submission: true},
	}, server.Scrobbles())
}
