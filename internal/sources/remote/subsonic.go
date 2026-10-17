// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// subsonicServer is a Subsonic-compatible server, such as Navidrome.
type subsonicServer struct {
	// client calls the server.
	client *subsonic.Client
	// openSubsonic records whether the last successful ping reported the OpenSubsonic
	// extensions, or holds nil before any ping succeeded.
	openSubsonic atomic.Pointer[bool]
	// covers maps the ID of each listed playlist to the cover art ID the listing gave it, when
	// the two differ, so [subsonicServer.Art] fetches a playlist's cover by its Ref.
	covers map[string]string
	// key is the source key the server's artists, albums, playlists and tracks carry.
	key string
	// mu guards covers.
	mu sync.Mutex
}

// subsonicPage is the most albums one getAlbumList2 call returns, and the most songs one
// search3 call returns. Servers cut a larger size to it, so a page that asks for more takes
// several calls.
const subsonicPage = 500

var (
	_ sources.Server          = (*subsonicServer)(nil)
	_ search.KindSearcher     = (*subsonicServer)(nil)
	_ sources.ArtistBrowser   = (*subsonicServer)(nil)
	_ sources.TrackBrowser    = (*subsonicServer)(nil)
	_ sources.PlaylistBrowser = (*subsonicServer)(nil)
)

// newSubsonicServer builds a Subsonic server from an account's credential fields.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - client: the HTTP client.
//
// Returns:
//   - *subsonicServer: the server.
//   - error: missing credentials or a bad URL.
func newSubsonicServer(
	acct *accounts.Account, fields map[string]secrets.Secret, client *http.Client,
) (*subsonicServer, error) {
	auth, err := subsonic.AuthFromFields(acct.User, fields)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	sub, err := subsonic.New(acct.URL, auth, client)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &subsonicServer{
		client: sub, openSubsonic: atomic.Pointer[bool]{}, covers: map[string]string{}, key: acct.Key(),
		mu: sync.Mutex{},
	}, nil
}

// AlbumTracks returns an album's songs, in the server's order, which is by disc and then by
// track. Each track's Ref is its song ID.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album ID.
//
// Returns:
//   - []sources.Track: the songs as tracks.
//   - error: [subsonic.ErrNotFound] for an album the server does not have, or the call failure.
func (s *subsonicServer) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, songs, err := s.client.Album(ctx, album)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return listing.Playable(songs, s.track), nil
}

// Describe pings the server, and records whether it reports the OpenSubsonic extensions.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: the server software, such as navidrome, or "".
//   - error: the ping failure.
func (s *subsonicServer) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	server, err := s.ping(ctx)
	if err != nil {
		return "", err
	}

	return server.Type, nil
}

// Search finds the artists, albums and songs that match query, through one search3 call that
// asks for up to limit of each.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - limit: the most artists, albums and songs to return, at most 500 of each.
//
// Returns:
//   - sources.Results: the matches, in the server's order.
//   - error: the call failure.
func (s *subsonicServer) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	return s.searchCounts(ctx, query, limit, limit, limit)
}

// SearchKind finds the matches of one kind for query, through one search3 call that asks for up
// to limit of that kind and none of the others.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - kind: the kind of match to return, which Search returns with the others for
//     [search.KindAll].
//   - limit: the most matches to return, at most 500.
//
// Returns:
//   - sources.Results: the matches of kind, in the server's order.
//   - error: the call failure.
func (s *subsonicServer) SearchKind(
	ctx context.Context, query string, kind search.Kind, limit int,
) (sources.Results, error) {
	switch kind {
	case search.KindArtists:
		return s.searchCounts(ctx, query, limit, 0, 0)
	case search.KindAlbums:
		return s.searchCounts(ctx, query, 0, limit, 0)
	case search.KindTracks:
		return s.searchCounts(ctx, query, 0, 0, limit)
	case search.KindAll:
		return s.Search(ctx, query, limit)
	default:
		return s.Search(ctx, query, limit)
	}
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *subsonicServer) Source() sources.Source { //nolint:ireturn // The sources.Server interface returns it.
	return subsonic.NewSource(s.client)
}

// album turns an album into a listed album.
//
// Parameters:
//   - album: the album as the server describes it.
//
// Returns:
//   - sources.Album: the album, whose Ref is its ID.
func (s *subsonicServer) album(album *subsonic.Album) sources.Album {
	return sources.Album{
		Source: s.key, Ref: album.ID, Title: album.Name, Artist: album.Artist, Genre: album.Genre,
		Added: album.Added(), Year: album.Year, Tracks: album.SongCount, Duration: album.Length(),
	}
}

// artist turns an artist into a listed artist.
//
// Parameters:
//   - artist: the artist as the server describes it.
//
// Returns:
//   - sources.Artist: the artist, whose Ref is its ID.
func (s *subsonicServer) artist(artist *subsonic.Artist) sources.Artist {
	return sources.Artist{Source: s.key, Ref: artist.ID, Name: artist.Name, Albums: artist.AlbumCount}
}

// ping pings the server and records whether it reports the OpenSubsonic extensions. A failed
// ping records nothing.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - subsonic.Server: what the server reports.
//   - error: the ping failure.
func (s *subsonicServer) ping(ctx context.Context) (subsonic.Server, error) {
	server, err := s.client.Ping(ctx)
	if err != nil {
		return subsonic.Server{}, err //nolint:wrapcheck // The caller names the source.
	}

	s.openSubsonic.Store(new(server.OpenSubsonic))

	return server, nil
}

// searchCounts finds the artists, albums and songs that match query, through one search3 call
// that asks for up to the given count of each, where 0 asks for none.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the words to match.
//   - artists: the most artists to return.
//   - albums: the most albums to return.
//   - songs: the most songs to return.
//
// Returns:
//   - sources.Results: the matches, in the server's order.
//   - error: the call failure.
func (s *subsonicServer) searchCounts(
	ctx context.Context, query string, artists, albums, songs int,
) (sources.Results, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	found, err := s.client.Search(ctx, query, artists, albums, songs)
	if err != nil {
		return sources.Results{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Results{
		Artists:   listing.Convert(found.Artists, s.artist),
		Albums:    listing.Convert(found.Albums, s.album),
		Tracks:    listing.Playable(found.Songs, s.track),
		Playlists: nil,
	}, nil
}

// track turns a song into a listed track.
//
// Parameters:
//   - song: the song.
//
// Returns:
//   - sources.Track: the track, whose Ref is the song ID and whose AlbumRef is its album's ID.
//   - bool: whether the song can be played, which takes an ID.
func (s *subsonicServer) track(song *subsonic.Song) (sources.Track, bool) {
	return sources.Track{
		Source: s.key, Ref: song.ID, Title: song.Title, Artist: song.Artist, Album: song.Album,
		AlbumRef: song.AlbumID, Genre: song.Genre,
		Format: playback.Format{
			Codec: song.Codec(), BitDepth: song.BitDepth, SampleRate: song.SamplingRate, Bitrate: max(song.BitRate, 0),
		},
		Gain: playback.NewGain(song.ReplayGain.TrackGain, song.ReplayGain.TrackPeak, song.ReplayGain.AlbumGain,
			song.ReplayGain.AlbumPeak),
		Year: song.Year, Disc: song.DiscNumber, Number: song.Track, Duration: song.Length(),
	}, song.ID != ""
}
