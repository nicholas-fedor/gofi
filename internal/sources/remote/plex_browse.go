// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"cmp"
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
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
// first, and the libraries in the server's order, walked as [plexServer.walk] describes. When
// query.Artist is set, the page holds that artist's albums, cut from the whole list one call
// returns.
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

	listed, err := s.walk(ctx, "albums", (*plex.Server).Albums, sources.ListQuery{
		Offset: query.Offset, Limit: query.Limit,
	})
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	return sources.Page[sources.Album]{Items: each(listed.Items, s.album), Total: listed.Total}, nil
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
		Genre: album.Genre(), Added: album.Added(), Year: album.Year, Tracks: album.LeafCount,
		Duration: album.Length(),
	}
}

// artist turns an artist into a listed artist. Its album count is 0, because Plex counts an
// artist's tracks, not its albums.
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
		Genre: track.Genre(), Format: plexFormat(track), Year: track.ReleaseYear(), Disc: track.ParentIndex,
		Number: track.Index, Duration: track.Length(),
	}, ok && part.Key != ""
}

// plexFormat returns how a track's first file is encoded: the codec its encoding names, or else
// its audio stream's or its container, and the bit depth and sample rate of its audio stream.
// Listings usually carry no streams, so those are mostly 0.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - playback.Format: the format, or the zero format for a track without a file.
func plexFormat(track *plex.Metadata) playback.Format {
	media, ok := track.FileMedia()
	if !ok {
		return playback.Format{Codec: "", BitDepth: 0, SampleRate: 0}
	}

	part := media.Part[0]
	stream := part.AudioStream()

	return playback.Format{
		Codec:    strings.ToUpper(cmp.Or(media.AudioCodec, stream.Codec, part.Container)),
		BitDepth: stream.BitDepth, SampleRate: stream.SamplingRate,
	}
}
