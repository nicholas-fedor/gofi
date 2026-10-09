// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// AlbumTracks returns an album's tracks in the server's order, which is by disc and then by
// track. Each track's Ref is its file's part key, and tracks without a file are left out.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album's rating key.
//
// Returns:
//   - []sources.Track: the playable tracks.
//   - error: [plex.ErrBadKey] for a ref that is not a rating key, [plex.ErrNotFound] for an
//     album the server does not have, or the call failure.
func (s *plexServer) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	tracks, err := s.children(ctx, album)
	if err != nil {
		return nil, err
	}

	return playable(tracks, s.track), nil
}

// Albums returns one page of the albums of every music library: each library's albums newest
// first, and the libraries in the server's order.
//
// Every page walks the libraries afresh, so no layout outlives a call. It lists the libraries,
// then asks each in turn for what the page still lacks, and reads the library's album count to
// find where the page starts in the next one. Once the page is full, each later library is
// still asked for one album, which reads its count, because a request for none can mean no
// limit. When query.Artist is set, the page holds that artist's albums, cut from the whole list
// one call returns.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page, whose Artist is an artist's rating key, or "" for every album.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, and how many the libraries hold together, or
//     how many the artist has.
//   - error: [ErrBadAlbumQuery], [plex.ErrBadKey] for an artist that is not a rating key,
//     [plex.ErrNotFound] for an artist the server does not have, or the call failure.
func (s *plexServer) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	err := checkAlbumQuery(query)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	if query.Artist != "" {
		return s.artistAlbums(ctx, query)
	}

	sections, err := s.musicSections(ctx)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	page := sources.Page[sources.Album]{Items: nil, Total: 0}
	skip := query.Offset

	for _, section := range sections {
		want := query.Limit - len(page.Items)

		listed, listErr := s.sectionAlbums(ctx, section.Key, skip, max(want, 1))
		if listErr != nil {
			return sources.Page[sources.Album]{}, listErr
		}

		// Whatever the offset still skips lies in the libraries after this one.
		skip = max(skip-listed.Total, 0)

		page.Total += listed.Total

		page.Items = append(page.Items, each(window(listed.Items, 0, want), s.album)...)
	}

	return page, nil
}

// Search finds the artists, albums and tracks that match query across every library, through
// one hubs search. The tracks it returns without their files are looked up together in one
// more call, and tracks still without a file are left out.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - limit: the most artists, albums and tracks to return. Below 1 sends no request.
//
// Returns:
//   - sources.Results: the matches, in the server's order.
//   - error: the call failure.
func (s *plexServer) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	if strings.TrimSpace(query) == "" || limit < 1 {
		return sources.Results{Artists: nil, Albums: nil, Tracks: nil}, nil
	}

	hubs, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Hub, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Search(callCtx, query, limit)
	})
	if err != nil {
		return sources.Results{}, err //nolint:wrapcheck // The caller names the source.
	}

	found := map[string][]plex.Metadata{}

	for i := range hubs {
		found[hubs[i].Type] = append(found[hubs[i].Type], hubs[i].Metadata...)
	}

	tracks := window(found[plex.ItemTrack], 0, limit)

	err = s.fillFiles(ctx, tracks)
	if err != nil {
		return sources.Results{}, err
	}

	return sources.Results{
		Artists: each(window(found[plex.ItemArtist], 0, limit), s.artist),
		Albums:  each(window(found[plex.ItemAlbum], 0, limit), s.album),
		Tracks:  playable(tracks, s.track),
	}, nil
}

// album turns an album into a listed album.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - sources.Album: the album, whose Ref is its rating key.
func (s *plexServer) album(album *plex.Metadata) sources.Album {
	return sources.Album{
		Source: s.key, Ref: string(album.RatingKey), Title: album.Title, Artist: album.ParentTitle,
		Year: album.Year, Tracks: album.LeafCount, Duration: album.Length(),
	}
}

// artist turns an artist into a listed artist. A search does not count an artist's albums.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - sources.Artist: the artist, whose Ref is its rating key.
func (s *plexServer) artist(artist *plex.Metadata) sources.Artist {
	return sources.Artist{Source: s.key, Ref: string(artist.RatingKey), Name: artist.Title, Albums: 0}
}

// artistAlbums returns one page of an artist's albums in the server's order, cut from the whole
// list one call returns.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page, already checked, whose Artist is the artist's rating key.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, and how many the artist has.
//   - error: [plex.ErrBadKey], [plex.ErrNotFound], or the call failure.
func (s *plexServer) artistAlbums(
	ctx context.Context, query sources.AlbumQuery,
) (sources.Page[sources.Album], error) {
	albums, err := s.children(ctx, query.Artist)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	return sources.Page[sources.Album]{
		Items: each(window(albums, query.Offset, query.Limit), s.album), Total: len(albums),
	}, nil
}

// children returns an item's children, an artist's albums or an album's tracks, renewing the
// token once when the server refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - key: the item's rating key.
//
// Returns:
//   - []plex.Metadata: the children.
//   - error: [plex.ErrBadKey], [plex.ErrNotFound], or the call failure.
func (s *plexServer) children(ctx context.Context, key string) ([]plex.Metadata, error) {
	children, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Metadata, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Children(callCtx, key)
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return children, nil
}

// fillFiles fills in the files of the tracks that have none, through one request for all of
// them. A track the server no longer has stays without a file.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - tracks: the tracks, whose missing files are filled in place.
//
// Returns:
//   - error: the call failure.
func (s *plexServer) fillFiles(ctx context.Context, tracks []plex.Metadata) error {
	var keys []string

	for i := range tracks {
		if _, ok := tracks[i].File(); !ok {
			keys = append(keys, string(tracks[i].RatingKey))
		}
	}

	if len(keys) == 0 {
		return nil
	}

	found, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Metadata, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Metadata(callCtx, keys)
	})
	if err != nil {
		return err //nolint:wrapcheck // The caller names the source.
	}

	// The server answers in its own order, so the files are matched up by rating key.
	media := make(map[string][]plex.Media, len(found))

	for i := range found {
		media[string(found[i].RatingKey)] = found[i].Media
	}

	for i := range tracks {
		if _, ok := tracks[i].File(); !ok {
			tracks[i].Media = media[string(tracks[i].RatingKey)]
		}
	}

	return nil
}

// musicSections lists the server's music libraries, renewing the token once when the server
// refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - []plex.Section: the music libraries, in the server's order.
//   - error: the call failure.
func (s *plexServer) musicSections(ctx context.Context) ([]plex.Section, error) {
	sections, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Section, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.MusicSections(callCtx)
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return sections, nil
}

// sectionAlbums returns one page of a music library's albums, newest first, renewing the token
// once when the server refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the listing timeout.
//   - key: the library's key.
//   - start: how many of the library's albums come before the page.
//   - size: the most albums the page holds, at least 1.
//
// Returns:
//   - sources.Page[plex.Metadata]: the albums, none when start lies at or past the library's
//     end, and how many the library holds.
//   - error: the call failure.
func (s *plexServer) sectionAlbums(
	ctx context.Context, key string, start, size int,
) (sources.Page[plex.Metadata], error) {
	page, err := plex.WithRefresh(ctx, s, func(server *plex.Server) (sources.Page[plex.Metadata], error) {
		// A large library's first sorted listing can take the server tens of seconds to build.
		callCtx, cancel := context.WithTimeout(ctx, listTimeout)
		defer cancel()

		albums, total, listErr := server.Albums(callCtx, key, start, size)
		if listErr != nil {
			return sources.Page[plex.Metadata]{}, fmt.Errorf("list albums: %w", listErr)
		}

		return sources.Page[plex.Metadata]{Items: albums, Total: total}, nil
	})
	if err != nil {
		return sources.Page[plex.Metadata]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return page, nil
}

// track turns a track into a listed track.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - sources.Track: the track, whose Ref is its file's part key.
//   - bool: whether the track can be played, which takes a file.
func (s *plexServer) track(track *plex.Metadata) (sources.Track, bool) {
	part, ok := track.File()

	return sources.Track{
		Source: s.key, Ref: part.Key, Title: track.Title, Artist: track.Artist(), Album: track.ParentTitle,
		Year: track.ReleaseYear(), Duration: track.Length(),
	}, ok && part.Key != ""
}
