// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// askAlbums returns the command that asks the listed source for one page of the picked
// artist's albums, under the pick's context, in the order the Albums tab lists one artist's
// albums. The command holds copies of what it needs, so it reads nothing of the state outside
// the update loop.
//
// Parameters:
//   - index: the index of the page.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumsMsg.
func (s *State) askAlbums(index int) tea.Cmd {
	browser, ctx, key, gen, seq := s.browser, s.artist.ctx, s.sourceKey, s.gen, s.artist.seq
	query := media.AlbumQuery{
		Artist: s.artist.ref, Offset: index * s.albums.Size(), Limit: s.albums.Size(), Sort: s.deps.Order(),
	}

	return func() tea.Msg {
		page, err := browser.Albums(ctx, query)
		if err != nil {
			err = fmt.Errorf("load albums: %w", err)
		}

		return albumsMsg{err: err, key: key, page: page, index: index, gen: gen, seq: seq}
	}
}

// askArtists returns the command that asks the listed source for one page of its artists,
// under the generation's context.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - index: the index of the page.
//
// Returns:
//   - tea.Cmd: the command, which delivers a pageMsg.
func (s *State) askArtists(ctx context.Context, index int) tea.Cmd {
	lister, key, gen := s.lister, s.sourceKey, s.gen
	query := media.ListQuery{Offset: index * s.artists.Size(), Limit: s.artists.Size()}

	return func() tea.Msg {
		page, err := lister.Artists(ctx, query)
		if err != nil {
			err = fmt.Errorf("load artists: %w", err)
		}

		return pageMsg{err: err, key: key, page: page, index: index, gen: gen}
	}
}

// askTracks returns the command that asks the listed source for the picked album's tracks,
// under the pick's context.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg.
func (s *State) askTracks() tea.Cmd {
	browser, ctx, ref, key, gen, seq := s.browser, s.album.ctx, s.album.ref, s.sourceKey, s.gen, s.album.seq

	return func() tea.Msg {
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			err = fmt.Errorf("load tracks: %w", err)
		}

		return tracksMsg{err: err, key: key, tracks: tracks, gen: gen, seq: seq}
	}
}

// loadAlbums asks for the pages of the picked artist's albums missing around the album cursor.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when nothing is picked or none is missing.
func (s *State) loadAlbums() tea.Cmd {
	if s.artist.ref == "" || !s.live(s.gen, s.sourceKey) {
		return nil
	}

	pages := s.albums.Missing(s.albumList.Cursor, s.rows)

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		cmds = append(cmds, s.askAlbums(index))
	}

	return tea.Batch(cmds...)
}

// loadArtists asks for the pages of artists missing around the artist cursor, under the
// generation the listing belongs to.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when the source cannot list its artists,
//     the listing is from an older generation or none is missing.
func (s *State) loadArtists() tea.Cmd {
	if s.lister == nil || !s.live(s.gen, s.sourceKey) {
		return nil
	}

	ctx, _ := s.deps.Lineup.Generation()
	pages := s.artists.Missing(s.artistList.Cursor, s.rows)

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		cmds = append(cmds, s.askArtists(ctx, index))
	}

	return tea.Batch(cmds...)
}

// pickAlbum picks the album under the album cursor, once it has loaded, and asks for its
// tracks. A new pick empties the Tracks column and cancels the requests of the one before it.
// The pick's requests derive from the artist pick's, so a new artist cancels them too.
//
// Returns:
//   - tea.Cmd: the command for the tracks, or nil when the pick stays or nothing is picked.
func (s *State) pickAlbum() tea.Cmd {
	ref := ""
	if album, ok := s.albums.Row(s.albumList.Cursor); ok {
		ref = album.Ref
	}

	if ref == s.album.ref {
		return nil
	}

	s.album.choose(s.artist.ctx, ref)
	s.clearTracks()

	if s.album.ref == "" {
		return nil
	}

	return s.askTracks()
}

// pickArtist picks the artist under the artist cursor, once it has loaded, and asks for the
// first pages of its albums. A new pick empties the Albums and Tracks columns and cancels the
// requests of the one before it.
//
// Returns:
//   - tea.Cmd: the commands for the albums, or nil when the pick stays or nothing is picked.
func (s *State) pickArtist() tea.Cmd {
	ref := ""
	if artist, ok := s.artists.Row(s.artistList.Cursor); ok {
		ref = artist.Ref
	}

	if ref == s.artist.ref {
		return nil
	}

	ctx, _ := s.deps.Lineup.Generation()

	s.artist.choose(ctx, ref)
	s.album.drop()
	s.albums.Reset()
	s.clearTracks()

	s.albumList = paging.Position{Cursor: 0, Offset: 0}

	return s.loadAlbums()
}

// allItems loads every track of an artist as queue items: each of the artist's albums in
// an order, and each album's tracks in disc and track order.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the browser of the artist's source.
//   - artist: the Ref of the artist.
//   - order: the order of the albums, such as the one the Albums column lists them in.
//
// Returns:
//   - []playback.Item: the artist's tracks.
//   - error: the failure to list the albums or their tracks.
func allItems(
	ctx context.Context, browser sources.Browser, artist string, order media.AlbumSort,
) ([]playback.Item, error) {
	var items []playback.Item

	for offset := 0; ; offset += paging.DefaultPageSize {
		query := media.AlbumQuery{Artist: artist, Offset: offset, Limit: paging.DefaultPageSize, Sort: order}

		page, err := browser.Albums(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("load albums: %w", err)
		}

		for i := range page.Items {
			tracks, err := sources.AlbumItems(ctx, browser, page.Items[i].Ref)
			if err != nil {
				return nil, err //nolint:wrapcheck // AlbumItems says which album failed to load.
			}

			items = append(items, tracks...)
		}

		end := offset + len(page.Items)
		if len(page.Items) < paging.DefaultPageSize || (page.Total >= 0 && end >= page.Total) {
			return items, nil
		}
	}
}
