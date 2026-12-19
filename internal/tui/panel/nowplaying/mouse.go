// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// upNextZone is an entry of the up next list. A double-click plays it.
type upNextZone struct {
	// ID is the entry's ID in the queue.
	ID uint64
}

// trackZone is the current track's title, whose right click opens the menu of what plays.
type trackZone struct{}

// artistZone is the current track's artist, which opens the artist's albums on its source.
type artistZone struct {
	// artist is the artist.
	artist catalog.Artist
}

// albumZone is the current track's album line, which opens the album's detail on its source with
// the cursor on the track.
type albumZone struct {
	// open is the ask that opens the album.
	open view.OpenAlbumMsg
}

// sourceZone is the Source row, which opens the Sources view on the source's card.
type sourceZone struct {
	// key is the source's key.
	key string
}

// scrobbleZone is the Scrobble row, which opens the Settings view at Scrobbling.
type scrobbleZone struct{}

// upNextHeadZone is the up next list's heading, which opens the Queue view.
type upNextHeadZone struct{}

// pageZone is a page button of the panel's top border, which shows its page.
type pageZone struct {
	// page is the page the button shows.
	page page
}

// Click acts on a click on a link or a page button of the view. A page button shows its page, and
// a link sends the TUI a request to open what it links to:
//   - the artist opens the artist's albums, and the album line the album's detail on the track.
//   - the Source row opens the Sources view on the source's card.
//   - the Scrobble row opens the Settings view at Scrobbling.
//   - the up next heading opens the Queue view.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the ask or the lyrics' fetch, or nil.
//   - bool: whether the zone is a link or a page button of the view.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case pageZone:
		s.page = zone.page

		return s.fetch(), true
	case artistZone:
		return ask.Ask(view.OpenArtistMsg{Artist: zone.artist}), true
	case albumZone:
		return ask.Ask(zone.open), true
	case sourceZone:
		return ask.Ask(view.FocusSourceMsg{Key: zone.key}), true
	case scrobbleZone:
		return ask.Ask(view.OpenSettingsMsg{Section: view.SettingsScrobbling}), true
	case upNextHeadZone:
		return ask.Ask(view.OpenTabMsg{Tab: view.TabQueue}), true
	default:
		return nil, false
	}
}

// Context acts on a right click of the current track's title, artist, album or source line: it
// gives the menu of what plays, as [view.PlayingMenu] makes it.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the menu.
//   - tea.Cmd: nil.
//   - bool: whether the zone is one of those lines and an item is current.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	switch tag.(type) {
	case trackZone, artistZone, albumZone, sourceZone:
		own, _, ok := view.PlayingMenu(s.rt.State())

		return own, nil, ok
	default:
		return view.ContextMenu{}, nil, false
	}
}

// CursorZone returns the tag of the current track's title, whose menu the menu key opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	if _, ok := s.rt.State().CurrentItem(); !ok {
		return nil
	}

	return trackZone{}
}

// DoubleClick acts on a double-click of an entry of the up next list: it plays the entry.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the jump to the entry, or nil.
//   - bool: whether the zone is an entry of the list.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(upNextZone)
	if !ok {
		return nil, false
	}

	ctrl := s.rt.Player

	return s.rt.Call(func(ctx context.Context) error {
		err := ctrl.Jump(ctx, zone.ID)
		if err != nil {
			return fmt.Errorf("play next: %w", err)
		}

		return nil
	}), true
}

// Scroll acts on a step of the wheel over the lyrics, which moves lyrics that are not synced a
// row, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone the wheel turned over.
//   - key: the arrow key the step stands for.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the wheel turned over the lyrics.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(lyricsZone); !ok {
		return nil, false
	}

	s.scrollLyrics(key)

	return nil, true
}

// markInfo marks the current track's title with the zone whose right click opens the menu of what
// plays, and its artist and album lines with the links that open them, when its source gives
// their refs.
//
// Parameters:
//   - cv: the canvas to mark.
//   - inside: the inside of the panel.
//   - row: the artist's row, above the album line.
//   - item: the current track.
//   - lines: the title, artist and album lines as the view draws them.
func markInfo(
	cv *canvas.Canvas, inside *layout.Rect, row int, item *queue.Item, lines *[layout.BlockRows]style.Segment,
) {
	col := inside.Col + infoCol

	markSpan(cv, inside, col, row-1, canvas.Width(lines[0].Text), trackZone{})

	if item.ArtistRef != "" {
		artist := catalog.Artist{Source: item.Source, Ref: item.ArtistRef, Name: item.Artist, Albums: 0}

		markSpan(cv, inside, col, row, canvas.Width(lines[1].Text), artistZone{artist: artist})
	}

	if item.Album != "" && item.AlbumRef != "" {
		album := catalog.Album{
			Added: time.Time{}, Source: item.Source, Ref: item.AlbumRef, Title: item.Album, SortTitle: "",
			Artist:    item.Artist,
			ArtistRef: item.ArtistRef, Genre: "", Year: item.Year, Tracks: 0, Duration: 0,
		}

		open := view.OpenAlbumMsg{Album: album, Track: item.Ref}

		markSpan(cv, inside, col, row+1, canvas.Width(lines[2].Text), albumZone{open: open})
	}
}

// markSpan marks width cells from col on a row of the panel with a zone, cut where the text
// written there is cut. A zone that would start left of the inside of the panel or below it marks
// nothing.
//
// Parameters:
//   - cv: the canvas to mark.
//   - inside: the inside of the panel.
//   - col: the first column.
//   - row: the canvas row.
//   - width: how many cells the zone takes.
//   - tag: the zone's tag.
func markSpan(cv *canvas.Canvas, inside *layout.Rect, col, row, width int, tag any) {
	width = min(width, inside.Col+inside.Width-endInset-col)
	if col < inside.Col || row >= inside.Row+inside.Height || width <= 0 {
		return
	}

	cv.MarkHover(col, row, width, 1, tag)
}
