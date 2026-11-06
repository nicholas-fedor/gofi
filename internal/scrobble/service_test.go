// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestServices covers the built-in services, ListenBrainz then Last.fm, and finding one by its
// name. A name of no service fails with the names there are.
func TestServices(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{ListenBrainz, Lastfm}, builtin.Names())

	service, err := builtin.Named(Lastfm)
	require.NoError(t, err)
	assert.Equal(t, "Last.fm", service.Label())

	_, err = builtin.Named("spotify")
	require.ErrorIs(t, err, ErrUnknownService)
	assert.EqualError(t, err, `unknown scrobbling service "spotify" (use listenbrainz or lastfm)`)
}
