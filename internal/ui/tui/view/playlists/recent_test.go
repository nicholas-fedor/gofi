// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestPlayOrigins covers the source each play names, as a favorite names its source. A play whose
// availability is not known is taken as one that can play.
func TestPlayOrigins(t *testing.T) {
	t.Parallel()

	plays := library.Plays{
		Plays: []history.Play{
			{Source: designtest.YouTubeKey}, {Source: designtest.GoneServerKey}, {Source: source.RadioKey},
		},
		Found: []availability.Availability{availability.Available, availability.SourceGone},
	}

	assert.Equal(t, []string{"YouTube", "source removed", "Internet radio"}, playOrigins(&plays, sourceName))
}

// TestPlayIcon covers the icon of a play: a station's for a station's play, and a track's for any
// other.
func TestPlayIcon(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"◎", "♪"}, []string{playIcon(source.RadioKey), playIcon(source.LocalKey)})
}
