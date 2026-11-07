// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// adding is an artist's add on its way. Its albums join the queue one at a time, each once its
// tracks load, under a context of its own that a source switch or a stop ends.
type adding struct {
	// ctx bounds the add's requests. It ends when the add stops or the generation changes.
	ctx context.Context //nolint:containedctx // The add's steps stop together when it stops.
	// browser lists the artist's albums and their tracks.
	browser source.Browser
	// cancel ends ctx.
	cancel context.CancelFunc
	// ref is the artist's Ref.
	ref string
	// name is the artist's name, which the toast of a stop names.
	name string
	// key is the key of the artist's source.
	key string
	// albums are the artist's albums, in the order they join the queue, or nil until listed.
	albums []catalog.Album
	// gen is the generation of the lineup the add started in.
	gen uint64
	// added is how many albums have joined the queue.
	added int
}

// addListedMsg delivers the albums an artist's add walks, or why they could not be listed.
type addListedMsg struct {
	// err is why the albums could not be listed, or nil.
	err error
	// add is the add they were listed for.
	add *adding
	// albums are the artist's albums, in order.
	albums []catalog.Album
}

// addedMsg delivers how one album's add went.
type addedMsg struct {
	// loadErr is why the album's tracks could not be loaded, or nil.
	loadErr error
	// addErr is why the controller refused them, or nil.
	addErr error
	// add is the add the album is part of.
	add *adding
}

// Copy of the toasts that tell where an artist's add stopped, from the artist add boards.
const (
	// stoppedTitle starts the title of an add the user stopped, before the artist's name.
	stoppedTitle = "Stopped adding "
	// failedTitle starts the title of an add that failed, before the artist's name.
	failedTitle = "Could not add "
	// addedCopy follows how many of the artist's albums joined the queue.
	addedCopy = " albums added"
)

// Copy of the artist add's progress, from the Artists adding board.
const (
	// addingCopy starts the progress, before the album being added.
	addingCopy = "adding "
	// ofCopy parts the album being added, or how many joined the queue, from how many albums the
	// artist has.
	ofCopy = " of "
	// albumCopy follows the count of an artist with one album.
	albumCopy = " album"
	// albumsCopy follows the count of an artist with several albums.
	albumsCopy = " albums"
)

// startAdd starts adding every album of the artist under the artist cursor, in the order the
// Albums column lists them. An add of another artist stops first, keeping what it added. An add
// of the same artist goes on as it was.
//
// Returns:
//   - tea.Cmd: the listing of the artist's albums, with the end of an add it stopped, or nil
//     when the cursor is on no loaded artist or the artist is already being added.
func (s *State) startAdd() tea.Cmd {
	artist, ok := s.artists.Focused()
	if !ok || artist.Ref == "" {
		return nil
	}

	if s.add != nil && s.add.ref == artist.Ref && s.add.key == s.artists.Key() {
		return nil
	}

	stopped := s.endAdd(nil)
	parent, gen := s.rt.Lineup.Generation()
	ctx, cancel := context.WithCancel(parent)
	order := s.order()

	add := &adding{
		ctx: ctx, cancel: cancel, browser: s.browser, albums: nil, ref: artist.Ref, name: artist.Name,
		key: s.artists.Key(), gen: gen, added: 0,
	}

	s.add = add

	return tea.Batch(stopped, func() tea.Msg {
		albums, err := source.ArtistAlbums(ctx, add.browser, add.ref, order)

		return addListedMsg{err: err, add: add, albums: albums}
	})
}

// landListed takes in an add's albums and starts adding the first. An answer for an add that
// stopped is dropped. The listing sets the source's status. A failure to list them ends the add,
// and an artist with no albums ends it with nothing to tell.
//
// Parameters:
//   - msg: the albums, or why they could not be listed.
//
// Returns:
//   - tea.Cmd: the add of the first album, or the add's end, or nil.
func (s *State) landListed(msg *addListedMsg) tea.Cmd {
	add := msg.add
	if add != s.add {
		return nil
	}

	s.rt.Lineup.Report(add.gen, add.key, msg.err)

	if msg.err != nil {
		return s.failAdd(msg.err)
	}

	if len(msg.albums) == 0 {
		return s.endAdd(nil)
	}

	add.albums = msg.albums

	return s.addNext()
}

// landAdded takes in how one album's add went, then adds the next one or ends the add. An answer
// for an add that stopped is dropped. The album's load sets the source's status, and a failure to
// load it or to add it ends the add.
//
// Parameters:
//   - msg: how the album's add went.
//
// Returns:
//   - tea.Cmd: the add of the next album, or the add's end, or nil.
func (s *State) landAdded(msg *addedMsg) tea.Cmd {
	add := msg.add
	if add != s.add {
		return nil
	}

	s.rt.Lineup.Report(add.gen, add.key, msg.loadErr)

	switch {
	case msg.loadErr != nil:
		return s.failAdd(msg.loadErr)
	case msg.addErr != nil:
		return s.failAdd(msg.addErr)
	default:
	}

	add.added++
	if add.added == len(add.albums) {
		// The last album joined, which needs no toast.
		add.cancel()

		s.add = nil

		return nil
	}

	return s.addNext()
}

// addNext loads the tracks of the add's next album and hands them to the controller. An album
// with no tracks counts as added without a call.
//
// Returns:
//   - tea.Cmd: the album's add, which delivers an addedMsg.
func (s *State) addNext() tea.Cmd {
	add, ctrl := s.add, s.rt.Player
	ref := add.albums[add.added].Ref

	return func() tea.Msg {
		items, err := source.AlbumItems(add.ctx, add.browser, ref)
		if err != nil {
			return addedMsg{loadErr: err, addErr: nil, add: add}
		}

		if len(items) == 0 {
			return addedMsg{loadErr: nil, addErr: nil, add: add}
		}

		err = ctrl.Add(add.ctx, items)
		if err != nil {
			return addedMsg{loadErr: nil, addErr: fmt.Errorf("add: %w", err), add: add}
		}

		return addedMsg{loadErr: nil, addErr: nil, add: add}
	}
}

// failAdd ends the add after err. A failure that came from the add's own end, as a source switch
// cancels it, is a stop.
//
// Parameters:
//   - err: why the add could not go on.
//
// Returns:
//   - tea.Cmd: the end of the add, or nil.
func (s *State) failAdd(err error) tea.Cmd {
	add := s.add
	if add.ctx.Err() != nil {
		return s.endAdd(nil)
	}

	return s.endAdd(err)
}

// endAdd ends the add on its way, which keeps the albums it added.
//
// Parameters:
//   - err: why it ended, or nil for a stop.
//
// Returns:
//   - tea.Cmd: the ask for the toast, or nil when no add runs, or when it was stopped before any
//     album joined.
func (s *State) endAdd(err error) tea.Cmd {
	add := s.add
	if add == nil {
		return nil
	}

	add.cancel()

	s.add = nil

	if err == nil && add.added == 0 {
		return nil
	}

	ended := endedToast(err, add.name, add.added, len(add.albums))

	return func() tea.Msg { return ended }
}

// addMenus returns the menus of the panel's top border with an add's progress before them, in
// the accent and parted from them by a dim separator. The progress reads the album being added
// and how many the artist has, as in "◐ adding 1 of 5 albums". Where that is too long for the
// border, it reads "◐ 1 of 5", then "◐" alone. It shows once the artist's albums are listed.
//
// Parameters:
//   - area: the panel area.
//   - menus: the menus the caller gives.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the menus, with the progress before them while an add runs and it fits.
func (s *State) addMenus(area *layout.Rect, menus []style.Segment, pal *style.Palette) []style.Segment {
	add := s.add
	if add == nil || len(add.albums) == 0 {
		return menus
	}

	at, of := strconv.Itoa(add.added+1), strconv.Itoa(len(add.albums))

	count := albumsCopy
	if len(add.albums) == 1 {
		count = albumCopy
	}

	busy := pal.Style(theme.Accent, theme.Background, true)
	parted := style.Segment{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator}

	for _, text := range []string{
		style.GlyphLoading + " " + addingCopy + at + ofCopy + of + count,
		style.GlyphLoading + " " + at + ofCopy + of,
		style.GlyphLoading,
	} {
		with := append([]style.Segment{{Style: busy, Text: text}, parted}, menus...)

		spec := panelOf(s, with)
		if style.MenusFit(area, &spec) {
			return with
		}
	}

	return menus
}

// endedToast returns the toast of an add that stopped before its last album joined the queue:
// where a stop by the user left it, or the failure that ended it, with where it got to once an
// album joined. The toast of a failure points at the log, where the TUI logs it.
//
// Parameters:
//   - err: why an album could not be added, or nil for an add the user stopped, by a source
//     switch, a reload or an add of another artist.
//   - artist: the artist's name.
//   - added: how many of the artist's albums joined the queue.
//   - albums: how many albums the artist has, or 0 when they could not be listed.
//
// Returns:
//   - panel.ToastMsg: the toast.
func endedToast(err error, artist string, added, albums int) panel.ToastMsg {
	progress := strconv.Itoa(added) + ofCopy + strconv.Itoa(albums) + addedCopy

	switch {
	case err == nil:
		return panel.ToastMsg{Err: nil, Title: stoppedTitle + artist, Body: progress, Kind: toast.Info}
	case added == 0:
		return panel.ToastMsg{Err: err, Title: failedTitle + artist, Body: toast.LogBody, Kind: toast.Error}
	default:
		return panel.ToastMsg{
			Err: err, Title: failedTitle + artist, Body: progress + style.Separator + toast.LogBody, Kind: toast.Error,
		}
	}
}
