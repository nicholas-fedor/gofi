// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// askTracks returns the command that asks the listed source for the picked album's tracks,
// under the pick's context.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg.
func (s *State) askTracks() tea.Cmd {
	browser, ctx, ref, key, gen, seq := s.browser, s.album.ctx, s.album.ref, s.artists.Key(), s.artists.Gen(),
		s.album.seq

	return func() tea.Msg {
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			err = fmt.Errorf("load tracks: %w", err)
		}

		return tracksMsg{err: err, key: key, tracks: tracks, gen: gen, seq: seq}
	}
}

// loadAlbums asks for the pages of the picked artist's albums missing around the album cursor,
// under the artist pick's context.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when nothing is picked, the listing is from an
//     older generation or none is missing.
func (s *State) loadAlbums() tea.Cmd {
	if s.artist.ref == "" {
		return nil
	}

	_, gen := s.deps.Lineup.Generation()

	return s.albums.Load(s.artist.ctx, gen)
}

// loadArtists asks for the pages of artists missing around the artist cursor, under the
// generation the listing belongs to.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when the source cannot list its artists,
//     the listing is from an older generation or none is missing.
func (s *State) loadArtists() tea.Cmd {
	ctx, gen := s.deps.Lineup.Generation()

	return s.artists.Load(ctx, gen)
}

// pickAlbum picks the album under the album cursor, once it has loaded, and asks for its
// tracks. A new pick empties the Tracks column and cancels the requests of the one before it.
// The pick's requests derive from the artist pick's, so a new artist cancels them too.
//
// Returns:
//   - tea.Cmd: the command for the tracks, or nil when the pick stays or nothing is picked.
func (s *State) pickAlbum() tea.Cmd {
	ref := ""
	if album, ok := s.albums.Focused(); ok {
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
	if artist, ok := s.artists.Focused(); ok {
		ref = artist.Ref
	}

	if ref == s.artist.ref {
		return nil
	}

	ctx, gen := s.deps.Lineup.Generation()

	s.artist.choose(ctx, ref)
	s.album.drop()
	s.clearTracks()

	var pager list.Pager[media.Album]

	if ref != "" {
		pager = albumPager(s.browser, ref, s.deps.Order())
	}

	s.albums.Reset(pickKey(s.artists.Key(), s.artist.seq), gen, pager)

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
	ctx context.Context, browser source.Browser, artist string, order media.AlbumSort,
) ([]playback.Item, error) {
	var items []playback.Item

	for offset := 0; ; offset += paging.DefaultPageSize {
		query := media.AlbumQuery{Artist: artist, Offset: offset, Limit: paging.DefaultPageSize, Sort: order}

		page, err := browser.Albums(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("load albums: %w", err)
		}

		for i := range page.Items {
			tracks, err := source.AlbumItems(ctx, browser, page.Items[i].Ref)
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

// albumPager returns what asks a source for a page of an artist's albums, in an order.
//
// Parameters:
//   - browser: the browser of the artist's source.
//   - artist: the Ref of the artist.
//   - order: the order of the albums, as the Albums tab lists one artist's albums when the
//     artist is picked.
//
// Returns:
//   - list.Pager[media.Album]: the pager.
func albumPager(browser source.Browser, artist string, order media.AlbumSort) list.Pager[media.Album] {
	return func(ctx context.Context, offset, limit int) (media.Page[media.Album], error) {
		page, err := browser.Albums(ctx, media.AlbumQuery{Artist: artist, Offset: offset, Limit: limit, Sort: order})
		if err != nil {
			return media.Page[media.Album]{}, fmt.Errorf("load albums: %w", err)
		}

		return page, nil
	}
}

// artistPager returns what asks a source for a page of its artists.
//
// Parameters:
//   - lister: lists the source's artists, or nil for a source that cannot.
//
// Returns:
//   - list.Pager[media.Artist]: the pager, or nil for a source that cannot list its artists.
func artistPager(lister source.ArtistBrowser) list.Pager[media.Artist] {
	if lister == nil {
		return nil
	}

	return func(ctx context.Context, offset, limit int) (media.Page[media.Artist], error) {
		page, err := lister.Artists(ctx, media.ListQuery{Offset: offset, Limit: limit})
		if err != nil {
			return media.Page[media.Artist]{}, fmt.Errorf("load artists: %w", err)
		}

		return page, nil
	}
}

// pickKey returns the key the Albums column's listing carries: the source's key and the artist
// pick, so a page asked for an earlier pick, even of the same artist, is dropped.
//
// Parameters:
//   - key: the key of the listed source.
//   - seq: the artist pick.
//
// Returns:
//   - string: the key.
func pickKey(key string, seq uint64) string {
	return key + "#" + strconv.FormatUint(seq, 10)
}
