// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestDepsSetting covers the setting that turns each service on and off: a scrobbling service's
// own, and the servers' for a music server's source key.
func TestDepsSetting(t *testing.T) {
	t.Parallel()

	deps := &Deps{Services: builtin}

	assert.Equal(t, settings.ListenBrainz, deps.setting(ListenBrainz))
	assert.Equal(t, settings.Lastfm, deps.setting(Lastfm))
	assert.Equal(t, settings.ScrobbleServers, deps.setting("subsonic:3"))
}

// TestDepsTargets covers where a play goes. A YouTube video's goes to ListenBrainz and Last.fm, as
// any track with an artist and a title does, and to no server, so no play waits for one. A
// server's track goes to its server too. A title on a stream goes to ListenBrainz alone.
func TestDepsTargets(t *testing.T) {
	t.Parallel()

	deps := &Deps{Services: builtin}
	video := Track{
		Source: "youtube:7", Ref: "nTR4o5Qy9dk", Artist: "The Coastals", Title: "Night Drive", Album: "",
		Length: 0, Radio: false,
	}
	served := Track{Source: "subsonic:3", Ref: "7", Artist: "", Title: "Song", Album: "", Length: 0, Radio: false}
	stream := Track{
		Source: "radio", Ref: "https://radio", Artist: "Bonobo", Title: "Kiara", Album: "", Length: 0,
		Radio: true,
	}

	assert.Equal(t, []string{ListenBrainz, Lastfm}, deps.targets(&video))
	assert.Equal(t, []string{"subsonic:3"}, deps.targets(&served), "no artist, so no scrobbling service")
	assert.Equal(t, []string{ListenBrainz}, deps.targets(&stream))
	assert.Equal(t, []string{ListenBrainz}, deps.taking(&stream))
}

// TestLabelOf covers the services' labels, which their own Label gives too, and a name gofi does
// not know, which names itself.
func TestLabelOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Last.fm", LabelOf(Lastfm))
	assert.Equal(t, listenBrainzService{}.Label(), LabelOf(ListenBrainz))
	assert.Equal(t, lastfmService{}.Label(), LabelOf(Lastfm))
	assert.Equal(t, "servers", LabelOf(Servers))
}
