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
	// playlists reports whether the page lists playlists as albums, which lands only while the
	// Albums tab lists playlists.
	playlists bool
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
	// playlist reports whether the tracks were a playlist's, which a failure to load them names.
	playlist bool
}

// loadAlbums asks the active source for the pages of albums missing around the cursor, under
// the current generation, so a source switch cancels them. While the artist filter is set, the
// pages hold only that artist's albums. While the grid shows, the pages cover its cards rather
// than the list's rows. The pages come in the order the sort menu puts in use.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when none is missing.
func (m *Model) loadAlbums() tea.Cmd {
	if _, ok := m.lineup.active(); !ok {
		return nil
	}

	visible := listRows(m.height)
	if m.view.grid.on {
		visible = m.view.grid.visible()
	}

	return m.fetchAlbums(m.view.albums.missing(m.view.albumList.cursor, visible))
}

// fetchAlbums asks the active source for pages of albums under the current generation, filtered
// to the artist while the artist filter is set, in the order in use for the listing, or for
// pages of its playlists while the Albums tab lists them.
//
// Parameters:
//   - pages: the indexes of the pages, which [window.missing] has marked in flight.
//
// Returns:
//   - tea.Cmd: one command per page, or nil when there is no source or no page.
func (m *Model) fetchAlbums(pages []int) tea.Cmd {
	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	if m.view.playlists {
		return m.fetchPlaylists(&src, pages)
	}

	ctx, gen := m.lineup.generation()
	win, order := m.view.albums, m.view.sort.inUse(m.view.artist)

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		query := sources.AlbumQuery{Artist: m.view.artist.ref, Offset: index * win.size, Limit: win.size, Sort: order}

		cmds = append(cmds, askAlbums(ctx, gen, &src, index, query))
	}

	return tea.Batch(cmds...)
}

// landAlbums takes in a page of albums and asks for the pages still missing. A page asked for
// in an older generation or of another source is stale and dropped, and so is a page of albums
// while the Albums tab lists playlists, or the other way round. A first page with no albums from
// a source that lists playlists makes the Albums tab list its playlists in their place. The
// outcome of a page that counts sets the source's status, and once the total of the full
// listing is known, the source's count. After a scan listed the local files again, the cursor
// goes back to its album once the album's row lands. The total of one artist's albums does not
// count the source, and neither does the total of a random listing, which counts one sample.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (m *Model) landAlbums(msg *albumPageMsg) tea.Cmd {
	src, ok := m.pageSource(msg)
	if !ok {
		return nil
	}

	m.lineup.report(msg.gen, msg.key, msg.err)

	if listsPlaylists(&src, &m.view, msg) {
		return m.showPlaylists()
	}

	if msg.err != nil {
		m.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load albums")
		m.view.albums.fail(msg.index, msg.err)

		m.view.held = ""

		return nil
	}

	m.view.albums.store(msg.index, msg.page)

	if total, more := m.view.albums.length(); !more && !m.view.artist.set() && !m.view.sort.samples(m.view.artist) {
		m.lineup.counted(msg.key, total)
	}

	m.keepAlbum()
	m.follow()

	cmd := m.loadAlbums()

	// Once every page around the cursor has landed without the album, it is not near enough
	// to find, and the cursor stays where it is.
	if m.view.albums.idle() {
		m.view.held = ""
	}

	return cmd
}

// pageSource returns the active source when a page of albums belongs to its listing: asked for
// in the current generation, of the active source, and of what the Albums tab lists, albums or
// playlists.
//
// Parameters:
//   - msg: the page.
//
// Returns:
//   - Source: the active source.
//   - bool: whether the page lands, false for a stale page.
func (m *Model) pageSource(msg *albumPageMsg) (Source, bool) {
	src, ok := m.lineup.active()
	_, gen := m.lineup.generation()

	return src, ok && msg.gen == gen && msg.key == src.Key && msg.playlists == m.view.playlists
}

// landTracks takes in the outcome of loading an album's tracks for play or add. The load sets
// the source's status, as a page of albums does, and either failure is logged and shows as a
// toast.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: nil, since an error toast has no timer.
func (m *Model) landTracks(msg *tracksMsg) tea.Cmd {
	m.lineup.report(msg.gen, msg.key, msg.loadErr)

	switch {
	case msg.loadErr != nil && msg.playlist:
		m.log.Warn().Err(msg.loadErr).Str("source", msg.key).Msg("could not load playlist")

		return m.failed(msg.loadErr, toastPlaylistTitle)
	case msg.loadErr != nil:
		m.log.Warn().Err(msg.loadErr).Str("source", msg.key).Msg("could not load album")

		return m.failed(msg.loadErr, toastAlbumTitle)
	case msg.playErr != nil:
		m.log.Warn().Err(msg.playErr).Msg("playback command failed")

		return m.failed(msg.playErr, toastPlayTitle)
	default:
		// The album plays or joins the queue.
		return nil
	}
}

// askAlbums returns the command that asks a source for one page of its albums.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - src: the source to ask.
//   - index: the index of the page, which the answer carries.
//   - query: the page to ask for.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumPageMsg.
func askAlbums(ctx context.Context, gen uint64, src *Source, index int, query sources.AlbumQuery) tea.Cmd {
	browser, key := src.Browser, src.Key

	return func() tea.Msg {
		page, err := browser.Albums(ctx, query)
		if err != nil {
			err = fmt.Errorf("load albums: %w", err)
		}

		return albumPageMsg{err: err, key: key, page: page, index: index, gen: gen, playlists: false}
	}
}

// albumItems loads an album's tracks as queue items, each knowing where it sits on the album.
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

	return albumQueue(tracks), nil
}
