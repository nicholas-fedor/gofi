// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
)

// drawNowPlayingTab draws the Now playing view in the main panel's place, with the current
// track's cover, its source as the sidebar names it, and the scrobbler's latest report.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state the view shows.
//   - vw: the TUI state, which holds the view, the covers, the sources and the report.
//   - pal: the styles to draw with.
func drawNowPlayingTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	item, _ := st.NowPlaying()
	look := nowplaying.Look{
		Cover:       vw.artwork.Playing(st, nowplaying.Tile(), pal.Theme.Color(theme.Background)),
		Scrobble:    &vw.scrobble.report,
		ServiceName: scrobbleName,
		Zones:       &nowplaying.Zones{UpNext: func(id uint64) any { return upNextEntryZone{id: id} }},
		Source:      nowViewSource(vw.lineup, item.Source),
	}

	nowplaying.Draw(cv, area, st, &vw.nowPlaying, &look, pal)
}

// nowViewSource names a track's source as the sidebar lists it, with a server's host after it,
// such as Navidrome · music.home.lan. A source the sidebar does not list shows its kind, such as
// Internet radio for a station.
//
// Parameters:
//   - lineup: the sources as the sidebar lists them.
//   - key: the key of the source, such as "subsonic:3".
//
// Returns:
//   - string: the source's display name, and its host when it has one.
func nowViewSource(lineup []tuiview.Choice, key string) string {
	for i := range lineup {
		if lineup[i].Key == key {
			return format.Join(lineup[i].Name, lineup[i].Host)
		}
	}

	return accounts.SourceLabel(key)
}

// nowPlayingKey handles a key press for the Now playing view. The view key opens the view, and
// while it shows, the view key and esc close it. Only the global and playback keys reach the
// model past the open view, so the hidden tab's list keys do nothing. The keys that open another
// view or the source menu close the view first and then reach the model.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the view took the key, so the model must not handle it.
func (m *Model) nowPlayingKey(key string) bool {
	now := &m.view.nowPlaying
	if !now.Open {
		return now.Key(key)
	}

	if now.Key(key) {
		return true
	}

	if coverLeaves(key) {
		now.Open = false

		return false
	}

	return !coverPasses(key)
}

// followOutput takes the device the audio output plays through from a snapshot into the output
// the Now playing view and Settings name. An output that follows the tracks' rates changes its
// rate between tracks. A snapshot that names no device, with no rate, changes nothing.
//
// Parameters:
//   - st: the snapshot.
func (m *Model) followOutput(st *playback.State) {
	output := &m.view.nowPlaying.Output
	if st.Output.SampleRate <= 0 || st.Output == *output {
		return
	}

	*output = st.Output

	if m.view.settings != nil {
		m.view.settings.SetOutput(*output)
	}
}
