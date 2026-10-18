// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// TestSourceLabel covers sourceLabel naming known, empty and unknown sources, and clock
// formatting hours and clamping negative durations to zero.
func TestSourceLabel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Local", sourceLabel("local"))
	assert.Equal(t, "Navidrome", sourceLabel("navidrome:3"))
	assert.Equal(t, "Internet radio", sourceLabel("radio"))
	assert.Equal(t, "YouTube", sourceLabel("youtube:7"))
	assert.Equal(t, "SoundCloud", sourceLabel("soundcloud:6"), "SoundCloud keeps its capital C")
	assert.Equal(t, "Unknown", sourceLabel(""))
	assert.Equal(t, "Funkwhale", sourceLabel("funkwhale"))
	assert.Equal(t, "1:02:03", format.Clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "0:00", format.Clock(-time.Second))
}

// TestUnlistedStatus covers internet radio showing as connected, and any other source the
// sidebar does not list as not checked yet.
func TestUnlistedStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, accounts.StatusConnected, unlistedStatus(sources.RadioKey))
	assert.Equal(t, accounts.StatusUnchecked, unlistedStatus(sources.LocalKey))
	assert.Equal(t, accounts.StatusUnchecked, unlistedStatus("navidrome:9"))
}

// TestSidebarName covers a source named as the sidebar lists it, and one the sidebar does not list,
// such as Podcast, by its kind.
func TestSidebarName(t *testing.T) {
	t.Parallel()

	lineup := []menuEntry{{key: "navidrome:3", name: "Home server", status: accounts.StatusConnected}}

	assert.Equal(t, "Home server", sidebarName(lineup, "navidrome:3"))
	assert.Equal(t, "Podcast", sidebarName(lineup, sources.PodcastKey))
}
