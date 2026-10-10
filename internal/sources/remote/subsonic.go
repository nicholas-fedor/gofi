// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// subsonicServer is a Subsonic-compatible server, such as Navidrome.
type subsonicServer struct {
	// client calls the server.
	client *subsonic.Client
	// openSubsonic records whether the last successful ping reported the OpenSubsonic
	// extensions, or holds nil before any ping succeeded.
	openSubsonic atomic.Pointer[bool]
	// key is the source key the server's artists, albums and tracks carry.
	key string
}

// subsonicPage is the most albums one getAlbumList2 call returns, and the most songs one
// search3 call returns. Servers cut a larger size to it, so a page that asks for more takes
// several calls.
const subsonicPage = 500

var (
	_ Server                = (*subsonicServer)(nil)
	_ search.Searcher       = (*subsonicServer)(nil)
	_ sources.ArtistBrowser = (*subsonicServer)(nil)
	_ sources.TrackBrowser  = (*subsonicServer)(nil)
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

	return &subsonicServer{client: sub, openSubsonic: atomic.Pointer[bool]{}, key: Key(acct)}, nil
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

	return playable(songs, s.track), nil
}

// Albums returns one page of the server's albums, the most recently added first. When
// query.Artist is set, the page holds that artist's albums in the server's order, cut from the
// whole list one getArtist call returns.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the page, whose Artist is an artist ID, or "" for every album.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, with the total Navidrome sends or
//     [sources.TotalUnknown], and the artist's album count for an artist's albums.
//   - error: [ErrBadAlbumQuery], [subsonic.ErrNotFound] for an artist the server does not have,
//     or the call failure.
func (s *subsonicServer) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	err := checkAlbumQuery(query)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	if query.Artist == "" {
		return s.newest(ctx, query)
	}

	albums, err := s.client.Artist(ctx, query.Artist)
	if err != nil {
		return sources.Page[sources.Album]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Page[sources.Album]{
		Items: each(window(albums, query.Offset, query.Limit), s.album), Total: len(albums),
	}, nil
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
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	found, err := s.client.Search(ctx, query, limit, limit, limit)
	if err != nil {
		return sources.Results{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Results{
		Artists: each(found.Artists, s.artist),
		Albums:  each(found.Albums, s.album),
		Tracks:  playable(found.Songs, s.track),
	}, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *subsonicServer) Source() sources.Source { //nolint:ireturn // The Server interface returns it.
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

// newest returns one page of the server's albums, the most recently added first, in as many
// getAlbumList2 calls as the server's page limit takes.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page, already checked.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, with the total the last call reported.
//   - error: the call failure.
func (s *subsonicServer) newest(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	page := sources.Page[sources.Album]{Items: nil, Total: sources.TotalUnknown}

	for len(page.Items) < query.Limit {
		want := min(query.Limit-len(page.Items), subsonicPage)

		albums, total, err := s.client.AlbumList(ctx, subsonic.ListNewest, query.Offset+len(page.Items), want)
		if err != nil {
			return sources.Page[sources.Album]{}, err //nolint:wrapcheck // The caller names the source.
		}

		// The client reports an unknown total as subsonic.TotalUnknown, which has the same value.
		page.Items, page.Total = append(page.Items, each(albums, s.album)...), total

		if len(albums) < want {
			break
		}
	}

	return page, nil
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

// track turns a song into a listed track.
//
// Parameters:
//   - song: the song.
//
// Returns:
//   - sources.Track: the track, whose Ref is the song ID.
//   - bool: whether the song can be played, which takes an ID.
func (s *subsonicServer) track(song *subsonic.Song) (sources.Track, bool) {
	return sources.Track{
		Source: s.key, Ref: song.ID, Title: song.Title, Artist: song.Artist, Album: song.Album,
		Genre: song.Genre,
		Format: playback.Format{
			Codec: song.Codec(), BitDepth: song.BitDepth, SampleRate: song.SamplingRate,
		},
		Year: song.Year, Disc: song.DiscNumber, Number: song.Track, Duration: song.Length(),
	}, song.ID != ""
}
