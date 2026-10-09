// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// albumPageMsg delivers one page of a source's albums, or why it could not be loaded.
type albumPageMsg struct {
	// err is why the page could not be loaded, or nil.
	err error
	// key is the key of the source the page was asked of.
	key string
	// page is the page the source returned.
	page sources.Page[sources.Album]
	// index is the index of the page in the listing.
	index int
	// gen is the generation of the source set the page was asked for in.
	gen uint64
}

// tracksMsg reports how loading an album's tracks for play or add went, and how the controller
// call that followed went.
type tracksMsg struct {
	// loadErr is why the tracks could not be loaded, or nil.
	loadErr error
	// playErr is why the controller refused the tracks, or nil. It says nothing about the source.
	playErr error
	// key is the key of the source the tracks were asked of.
	key string
	// gen is the generation of the source set the key was pressed in.
	gen uint64
}

// loadAlbums asks the active source for the pages of albums missing around the cursor, under
// the current generation, so a source switch cancels them.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when none is missing.
func (m *Model) loadAlbums() tea.Cmd {
	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	ctx, gen := m.lineup.generation()
	win := m.view.albums
	pages := win.missing(m.view.albumList.cursor, compactListRows(m.height))

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		cmds = append(cmds, askAlbums(ctx, gen, &src, index, win.size))
	}

	return tea.Batch(cmds...)
}

// landAlbums takes in a page of albums and asks for the pages still missing. A page asked for
// in an older generation or of another source is stale and dropped. The outcome of a page
// that counts sets the source's status, and once the listing's total is known, the source's
// count.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (m *Model) landAlbums(msg *albumPageMsg) tea.Cmd {
	src, ok := m.lineup.active()
	_, gen := m.lineup.generation()

	if !ok || msg.gen != gen || msg.key != src.Key {
		return nil
	}

	m.lineup.report(msg.gen, msg.key, msg.err)

	if msg.err != nil {
		m.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load albums")
		m.view.albums.fail(msg.index, msg.err)

		return nil
	}

	m.view.albums.store(msg.index, msg.page)

	if total, more := m.view.albums.length(); !more {
		m.lineup.counted(msg.key, total)
	}

	m.follow()

	return m.loadAlbums()
}

// landTracks takes in the outcome of loading an album's tracks for play or add. The load sets
// the source's status, as a page of albums does, and either failure is logged.
//
// Parameters:
//   - msg: the outcome.
func (m *Model) landTracks(msg *tracksMsg) {
	m.lineup.report(msg.gen, msg.key, msg.loadErr)

	switch {
	case msg.loadErr != nil:
		m.log.Warn().Err(msg.loadErr).Str("source", msg.key).Msg("could not load album")
	case msg.playErr != nil:
		m.log.Warn().Err(msg.playErr).Msg("playback command failed")
	default:
		// The album plays or joins the queue.
	}
}

// askAlbums returns the command that asks a source for one page of its albums.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - src: the source to ask.
//   - index: the index of the page.
//   - size: how many albums a page holds.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumPageMsg.
func askAlbums(ctx context.Context, gen uint64, src *Source, index, size int) tea.Cmd {
	browser, key := src.Browser, src.Key

	return func() tea.Msg {
		page, err := browser.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: index * size, Limit: size})
		if err != nil {
			err = fmt.Errorf("load albums: %w", err)
		}

		return albumPageMsg{err: err, key: key, page: page, index: index, gen: gen}
	}
}

// albumItems loads an album's tracks as queue items.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the browser of the album's source.
//   - album: the Ref of the album.
//
// Returns:
//   - []playback.Item: the album's tracks in order.
//   - error: the failure to list the tracks.
func albumItems(ctx context.Context, browser sources.Browser, album string) ([]playback.Item, error) {
	tracks, err := browser.AlbumTracks(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("load album: %w", err)
	}

	items := make([]playback.Item, 0, len(tracks))
	for i := range tracks {
		items = append(items, tracks[i].Item())
	}

	return items, nil
}
