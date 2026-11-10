// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// sectionLister asks a server for one page of a music library's items of one kind, in the
// order that kind lists in. The method expressions (*pms.MediaServer).Artists and
// (*pms.MediaServer).AllTracks do so, and the album lister of each order does for albums.
type sectionLister func(
	server *pms.MediaServer, ctx context.Context, sectionKey string, start, size int,
) ([]pms.Metadata, int, error)

// Limits of reading a playlist's entries.
const (
	// plexEntries is the most entries of a playlist one request asks for. A longer playlist takes
	// several requests.
	plexEntries = 500
)

// Artists returns one page of the artists of every music library, and every page walks the
// libraries afresh. Each library's artists come by name. The libraries come in the server's
// order, so a second library's artists follow the first's. Each artist's Ref is its rating key,
// which selects its albums through [catalog.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, with an album count of 0, and how many the
//     libraries hold together.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Artists(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	listed, err := s.walk(ctx, "artists", (*pms.MediaServer).Artists, query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	return catalog.Page[catalog.Artist]{Items: catalog.Convert(listed.Items, s.artist), Total: listed.Total}, nil
}

// Tracks returns one page of the tracks of every music library, and every page walks the
// libraries afresh. Each library's tracks come by album artist, album, disc and track. The
// libraries come in the server's order. Each track's Ref is its rating key, and tracks without
// a file are left out.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the playable tracks, and how many the libraries hold
//     together.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Tracks(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	listed, err := s.walk(ctx, "tracks", (*pms.MediaServer).AllTracks, query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	return catalog.Page[catalog.Track]{Items: catalog.Playable(listed.Items, s.track), Total: listed.Total}, nil
}

// Playlists returns one page of the server's audio playlists, the account's own, through one
// request with the listing's total. It renews the token once when the server refuses it. Each
// playlist's Ref is its rating key, which [server.PlaylistTracks] takes. The image the listing
// names, its poster or else its composite, is kept for [server.Art]. Plex names no owner, so
// every Owner is "".
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, each with its entry count and length, and
//     how many the listing holds.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Playlists(
	ctx context.Context, query catalog.ListQuery,
) (catalog.Page[catalog.Playlist], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	listed, err := WithRefresh(ctx, s, func(server *pms.MediaServer) (catalog.Page[pms.Metadata], error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		items, total, listErr := server.Playlists(callCtx, query.Offset, query.Limit)
		if listErr != nil {
			return catalog.Page[pms.Metadata]{}, fmt.Errorf("list playlists: %w", listErr)
		}

		return catalog.Page[pms.Metadata]{Items: items, Total: total}, nil
	})
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	s.keepPlaylistArt(listed.Items)

	return catalog.Page[catalog.Playlist]{Items: catalog.Convert(listed.Items, s.playlist), Total: listed.Total}, nil
}

// PlaylistTracks returns a playlist's tracks in playlist order, in as many requests as its
// length takes, and reads at most 100,000 entries. Each request renews the token once when the server refuses it. The
// entries carry no streams, so their own metadata is looked up as an album's tracks' is. That
// gives each track its bit depth, sample rate and gain data. Each track's Ref is its rating
// key, and entries without a file are left out.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - playlist: the playlist's rating key.
//
// Returns:
//   - []catalog.Track: the playable tracks.
//   - error: [pms.ErrBadKey] for a ref that is not a rating key, [pms.ErrNotFound] for a
//     playlist the server does not have, or the call failure.
func (s *server) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	entries, err := catalog.Collect(ctx, plexEntries,
		func(ctx context.Context, start int) (catalog.Page[pms.Metadata], error) {
			return s.playlistEntries(ctx, playlist, start)
		})
	if err != nil {
		return nil, err
	}

	err = s.fillStreams(ctx, entries)
	if err != nil {
		return nil, err
	}

	return catalog.Playable(entries, s.track), nil
}

// musicSections lists the server's music libraries, renewing the token once when the server
// refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - []pms.Section: the music libraries, in the server's order.
//   - error: the call failure.
func (s *server) musicSections(ctx context.Context) ([]pms.Section, error) {
	sections, err := WithRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Section, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.MusicSections(callCtx)
	})
	if err != nil {
		return nil, err
	}

	return sections, nil
}

// sectionPage returns one page of a music library's items of one kind, renewing the token once
// when the server refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the listing timeout.
//   - kind: names the items in errors, such as albums.
//   - list: asks for the page.
//   - key: the library's key.
//   - page: the page of the library's items, whose limit is at least 1.
//
// Returns:
//   - catalog.Page[pms.Metadata]: the items, none when the page starts at or past the
//     library's end, and how many the library holds.
//   - error: the call failure.
func (s *server) sectionPage(
	ctx context.Context, kind string, list sectionLister, key string, page catalog.ListQuery,
) (catalog.Page[pms.Metadata], error) {
	listed, err := WithRefresh(ctx, s, func(server *pms.MediaServer) (catalog.Page[pms.Metadata], error) {
		// A large library's first sorted listing can take the server tens of seconds to build.
		callCtx, cancel := context.WithTimeout(ctx, listTimeout)
		defer cancel()

		items, total, listErr := list(server, callCtx, key, page.Offset, page.Limit)
		if listErr != nil {
			return catalog.Page[pms.Metadata]{}, fmt.Errorf("list %s: %w", kind, listErr)
		}

		return catalog.Page[pms.Metadata]{Items: items, Total: total}, nil
	})
	if err != nil {
		return catalog.Page[pms.Metadata]{}, err
	}

	return listed, nil
}

// walk returns one page of one kind of item across every music library. Each library's items
// come in the order that kind lists in. The libraries come in the server's order. The listing
// is not sorted across libraries.
//
// Every page walks the libraries afresh, so no layout outlives a call. It lists the libraries,
// then asks each in turn for what the page still lacks. It reads each library's count of the
// kind to find where the page starts in the next one. Once the page is full, each later
// library is still asked for one item, which reads its count. A request for none would not do,
// because it can mean no limit.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - kind: names the items in errors, such as albums.
//   - list: asks for one page of a library's items.
//   - query: the page, already checked.
//
// Returns:
//   - catalog.Page[pms.Metadata]: the items, and how many the libraries hold together.
//   - error: the call failure.
func (s *server) walk(
	ctx context.Context, kind string, list sectionLister, query catalog.ListQuery,
) (catalog.Page[pms.Metadata], error) {
	sections, err := s.musicSections(ctx)
	if err != nil {
		return catalog.Page[pms.Metadata]{}, err
	}

	page := catalog.Page[pms.Metadata]{Items: nil, Total: 0}
	skip := query.Offset

	for _, section := range sections {
		want := query.Limit - len(page.Items)

		listed, listErr := s.sectionPage(ctx, kind, list, section.Key, catalog.ListQuery{
			Offset: skip, Limit: max(want, 1),
		})
		if listErr != nil {
			return catalog.Page[pms.Metadata]{}, listErr
		}

		// Whatever the offset still skips lies in the libraries after this one.
		skip = max(skip-listed.Total, 0)

		page.Total += listed.Total

		page.Items = append(page.Items, catalog.PageItems(listed.Items, 0, want)...)
	}

	return page, nil
}

// keepPlaylistArt records the image path of each listed playlist that names one, so a
// playlist's image is found by its rating key.
//
// Parameters:
//   - lists: the listed playlists.
func (s *server) keepPlaylistArt(lists []pms.Metadata) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range lists {
		if art := lists[i].Art(); art != "" {
			s.playlistArt[string(lists[i].RatingKey)] = art
		}
	}
}

// playlist turns a playlist into a listed playlist.
//
// Parameters:
//   - list: the playlist.
//
// Returns:
//   - catalog.Playlist: the playlist, whose Ref is its rating key.
func (s *server) playlist(list *pms.Metadata) catalog.Playlist {
	return catalog.Playlist{
		Source: s.key, Ref: string(list.RatingKey), Title: list.Title, Owner: "", Count: list.LeafCount,
		Duration: list.Length(),
	}
}

// playlistEntries returns one page of a playlist's entries, renewing the token once when the
// server refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist's rating key.
//   - start: how many entries come before the page.
//
// Returns:
//   - catalog.Page[pms.Metadata]: the entries, and how many the playlist holds.
//   - error: [pms.ErrBadKey], [pms.ErrNotFound], or the call failure.
func (s *server) playlistEntries(
	ctx context.Context, playlist string, start int,
) (catalog.Page[pms.Metadata], error) {
	page, err := WithRefresh(ctx, s, func(server *pms.MediaServer) (catalog.Page[pms.Metadata], error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		items, total, listErr := server.PlaylistItems(callCtx, playlist, start, plexEntries)
		if listErr != nil {
			return catalog.Page[pms.Metadata]{}, fmt.Errorf("list playlist %s: %w", playlist, listErr)
		}

		return catalog.Page[pms.Metadata]{Items: items, Total: total}, nil
	})
	if err != nil {
		return catalog.Page[pms.Metadata]{}, err
	}

	return page, nil
}

// playlistImage returns the server path of the image the last playlist listing named for the
// playlist whose rating key is ref.
//
// Parameters:
//   - ref: an album's or a playlist's rating key.
//
// Returns:
//   - string: the path, for [pms.MediaServer.Image].
//   - bool: whether ref is a listed playlist with an image.
func (s *server) playlistImage(ref string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path, ok := s.playlistArt[ref]

	return path, ok
}
