// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package adding

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// State is the Artists view's add of an artist's albums, which runs one add at a time.
//
// The albums join the queue one at a time, each once its tracks load, and each add runs under its
// own context. A source switch or a stop ends it. The fields of an add stay after it ends until the
// next add starts.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// ctx bounds the requests of the add. It ends when the add stops or the generation changes, and
	// is nil before the first add.
	ctx context.Context //nolint:containedctx // The add's steps stop together when it stops.
	// browser lists the artist's albums and their tracks.
	browser source.Browser
	// lineup gives each add its generation and takes the outcome of its listings and loads.
	lineup view.Lineup
	// player takes the albums that join the queue.
	player view.Player
	// cancel ends ctx, or is nil while no add runs.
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
	// seq counts the adds. Each answer has the count of the add it is for, and an answer for an add
	// that ended is dropped.
	seq uint64
}

// AddListedMsg delivers the albums an artist's add walks, or why they could not be listed.
type AddListedMsg struct {
	// err is why the albums could not be listed, or nil.
	err error
	// albums are the artist's albums, in order.
	albums []catalog.Album
	// seq is the add they were listed for.
	seq uint64
}

// AddedMsg delivers how one album's add went.
type AddedMsg struct {
	// loadErr is why the album's tracks could not be loaded, or nil.
	loadErr error
	// addErr is why the controller refused them, or nil.
	addErr error
	// seq is the add the album is part of.
	seq uint64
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

// Copy of the progress of an artist's add, from the Artists adding board.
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

// New returns the add of the Artists view, with no add running.
//
// Parameters:
//   - lineup: the lineup whose generation each add runs in, and which takes the outcome of the
//     listings and loads.
//   - player: the controller the albums join the queue through.
//
// Returns:
//   - *State: the add.
func New(lineup view.Lineup, player view.Player) *State {
	return &State{
		ctx: nil, browser: nil, lineup: lineup, player: player, cancel: nil, ref: "", name: "", key: "", albums: nil,
		gen: 0, added: 0, seq: 0,
	}
}

// AddMenus returns the menus of the panel's top border with the progress of an add before them, in
// the accent and parted from them by a dim separator.
//
// The progress reads the album being added and how many the artist has, as in "◐ adding 1 of 5
// albums". Where that is too long for the border, it reads "◐ 1 of 5" and then "◐" alone. It shows
// once the artist's albums are listed.
//
// Parameters:
//   - area: the panel area.
//   - menus: the menus the caller gives.
//   - panel: the panel's borders, of which the progress shares the top one with the menus.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the menus, with the progress before them while an add runs and it fits.
func (a *State) AddMenus(
	area *layout.Rect, menus []style.Segment, panel *style.Panel, pal *style.Palette,
) []style.Segment {
	if a.cancel == nil || len(a.albums) == 0 {
		return menus
	}

	at, of := strconv.Itoa(a.added+1), strconv.Itoa(len(a.albums))

	count := albumsCopy
	if len(a.albums) == 1 {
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

		spec := *panel

		spec.Menus = with

		if style.MenusFit(area, &spec) {
			return with
		}
	}

	return menus
}

// LandAdded takes in how one album's add went and then adds the next one or ends the add.
//
// An answer for an add that stopped is dropped. The album's load sets the source's status, and a
// failure to load it or to add it ends the add.
//
// Parameters:
//   - msg: how the album's add went.
//
// Returns:
//   - tea.Cmd: the add of the next album, or the end of the add, or nil.
func (a *State) LandAdded(msg *AddedMsg) tea.Cmd {
	if a.cancel == nil || msg.seq != a.seq {
		return nil
	}

	a.lineup.Report(a.gen, a.key, msg.loadErr)

	switch {
	case msg.loadErr != nil:
		return a.failAdd(msg.loadErr)
	case msg.addErr != nil:
		return a.failAdd(msg.addErr)
	default:
	}

	a.added++
	if a.added == len(a.albums) {
		// The last album joined, which needs no toast.
		a.cancel()

		a.cancel = nil

		return nil
	}

	return a.addNext()
}

// LandListed takes in the albums of an add and starts adding the first.
//
// An answer for an add that stopped is dropped. The listing sets the source's status. A failure to
// list them ends the add, as does an artist with no albums, which leaves nothing to tell.
//
// Parameters:
//   - msg: the albums, or why they could not be listed.
//
// Returns:
//   - tea.Cmd: the add of the first album, or the end of the add, or nil.
func (a *State) LandListed(msg *AddListedMsg) tea.Cmd {
	if a.cancel == nil || msg.seq != a.seq {
		return nil
	}

	a.lineup.Report(a.gen, a.key, msg.err)

	if msg.err != nil {
		return a.failAdd(msg.err)
	}

	if len(msg.albums) == 0 {
		return a.endAdd(nil)
	}

	a.albums = msg.albums

	return a.addNext()
}

// StartAdd starts adding every album of an artist, in the order the Albums column lists them. An
// add of another artist stops first, keeping what it added. An add of the same artist goes on as it
// was.
//
// Parameters:
//   - artist: the artist under the artist cursor.
//   - key: the key of the artist's source.
//   - browser: the browser of the artist's source.
//   - order: the order of the artist's albums.
//
// Returns:
//   - tea.Cmd: the listing of the artist's albums, with the end of an add it stopped, or nil when
//     the artist has not loaded or is already being added.
func (a *State) StartAdd(
	artist *catalog.Artist, key string, browser source.Browser, order catalog.AlbumSort,
) tea.Cmd {
	if artist.Ref == "" {
		return nil
	}

	if a.cancel != nil && a.ref == artist.Ref && a.key == key {
		return nil
	}

	stopped := a.endAdd(nil)
	parent, gen := a.lineup.Generation()
	ctx, cancel := context.WithCancel(parent)
	ref := artist.Ref

	a.seq++

	//nolint:fatcontext // Each add derives from the generation's context, never from the add before it.
	a.ctx, a.cancel, a.browser, a.albums = ctx, cancel, browser, nil
	a.ref, a.name, a.key, a.gen, a.added = ref, artist.Name, key, gen, 0

	seq := a.seq

	return tea.Batch(stopped, func() tea.Msg {
		albums, err := source.ArtistAlbums(ctx, browser, ref, order)

		return AddListedMsg{err: err, albums: albums, seq: seq}
	})
}

// addNext loads the tracks of the next album to add and passes them to the controller. An album
// with no tracks counts as added without a call.
//
// Returns:
//   - tea.Cmd: the album's add, which delivers an AddedMsg.
func (a *State) addNext() tea.Cmd {
	ctx, browser, player, seq := a.ctx, a.browser, a.player, a.seq
	ref := a.albums[a.added].Ref

	return func() tea.Msg {
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			return AddedMsg{loadErr: fmt.Errorf("load album: %w", err), addErr: nil, seq: seq}
		}

		items := queue.Of(tracks)

		if len(items) == 0 {
			return AddedMsg{loadErr: nil, addErr: nil, seq: seq}
		}

		err = player.Add(ctx, items)
		if err != nil {
			return AddedMsg{loadErr: nil, addErr: fmt.Errorf("add: %w", err), seq: seq}
		}

		return AddedMsg{loadErr: nil, addErr: nil, seq: seq}
	}
}

// endAdd ends the add that is running. The albums it added remain in the queue.
//
// Parameters:
//   - err: why it ended, or nil for a stop.
//
// Returns:
//   - tea.Cmd: the ask for the toast, or nil when no add runs, or when it was stopped before any
//     album joined.
func (a *State) endAdd(err error) tea.Cmd {
	if a.cancel == nil {
		return nil
	}

	a.cancel()

	a.cancel = nil

	if err == nil && a.added == 0 {
		return nil
	}

	ended := endedToast(err, a.name, a.added, len(a.albums))

	return func() tea.Msg { return ended }
}

// failAdd ends the add after a failure. A failure that came from the end of the add itself, such as
// when a source switch cancels it, counts as a stop.
//
// Parameters:
//   - err: why the add could not go on.
//
// Returns:
//   - tea.Cmd: the end of the add, or nil.
func (a *State) failAdd(err error) tea.Cmd {
	if a.ctx.Err() != nil {
		return a.endAdd(nil)
	}

	return a.endAdd(err)
}

// endedToast returns the toast of an add that stopped before its last album joined the queue. It
// says where a stop by the user left it, or the failure that ended it, with where it got to once an
// album joined.
//
// The toast of a failure says what went wrong, and the TUI logs the failure.
//
// Parameters:
//   - err: why an album could not be added, or nil for an add the user stopped, by a source switch,
//     a reload, or an add of another artist.
//   - artist: the artist's name.
//   - added: how many of the artist's albums joined the queue.
//   - albums: how many albums the artist has, or 0 when they could not be listed.
//
// Returns:
//   - ask.ToastMsg: the toast.
func endedToast(err error, artist string, added, albums int) ask.ToastMsg {
	progress := strconv.Itoa(added) + ofCopy + strconv.Itoa(albums) + addedCopy

	switch {
	case err == nil:
		return ask.ToastMsg{Err: nil, Title: stoppedTitle + artist, Body: progress, Kind: ask.Info}
	case added == 0:
		return ask.ToastMsg{Err: err, Title: failedTitle + artist, Body: ask.FailureBody(err), Kind: ask.Error}
	default:
		return ask.ToastMsg{
			Err: err, Title: failedTitle + artist, Body: progress + style.Separator + ask.FailureBody(err),
			Kind: ask.Error,
		}
	}
}
