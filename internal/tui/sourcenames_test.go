// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestClock covers clock formatting hours and clamping negative durations to zero.
func TestClock(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1:02:03", format.Clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "0:00", format.Clock(-time.Second))
}

// TestUnlistedStatus covers internet radio showing as connected, and any other source the
// sidebar does not list as not checked yet.
func TestUnlistedStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, source.StatusConnected, sourcelist.UnlistedStatus(source.RadioKey))
	assert.Equal(t, source.StatusUnchecked, sourcelist.UnlistedStatus(source.LocalKey))
	assert.Equal(t, source.StatusUnchecked, sourcelist.UnlistedStatus("subsonic:9"))
}

// TestSidebarName covers a source named as the sidebar lists it, and one the sidebar does not list,
// such as Podcast, by its kind.
func TestSidebarName(t *testing.T) {
	t.Parallel()

	lineup := []sourcelist.Choice{{Key: "subsonic:3", Name: "Home server", Status: source.StatusConnected}}

	kinds := (*accountstest.Accounts)(nil)

	assert.Equal(t, "Home server", sidebarName(lineup, kinds, "subsonic:3"))
	assert.Equal(t, "Podcast", sidebarName(lineup, kinds, source.PodcastKey))
	assert.Equal(t, "SoundCloud", sidebarName(lineup, kinds, "soundcloud:7"), "an unlisted source shows its kind's label")
}
