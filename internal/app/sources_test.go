// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
)

// TestScrobbleServices covers the one table of scrobbling services, which the scrobbler, the
// keepers, and the scrobble commands share. It lists ListenBrainz then Last.fm, on their own API
// roots, or on a fake's root wherever the end-to-end tests give one.
func TestScrobbleServices(t *testing.T) {
	t.Parallel()

	services := scrobbleServices(&e2eenv.Overrides{})
	assert.Equal(t, []string{scrobble.ListenBrainz, scrobble.Lastfm}, services.Names())
	assert.Equal(t, scrobble.Services{
		listenbrainz.NewService(listenbrainz.DefaultURL), lastfm.NewService(lastfm.DefaultURL),
	}, services)

	assert.Equal(t, scrobble.Services{
		listenbrainz.NewService("http://127.0.0.1:1"), lastfm.NewService(lastfm.DefaultURL),
	}, scrobbleServices(&e2eenv.Overrides{ListenBrainz: "http://127.0.0.1:1"}))
	assert.Equal(t, scrobble.Services{
		listenbrainz.NewService(listenbrainz.DefaultURL), lastfm.NewService("http://127.0.0.1:2"),
	}, scrobbleServices(&e2eenv.Overrides{Lastfm: "http://127.0.0.1:2"}))
}
