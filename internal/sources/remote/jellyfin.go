// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// jellyfinServer is a Jellyfin server, seen as one user.
type jellyfinServer struct {
	// client calls the server.
	client *jellyfin.Client
	// userID is the user whose library is browsed, searched, synced and played.
	userID string
	// key is the source key the server's artists, albums and tracks carry.
	key string
}

// Jellyfin source details.
const (
	// FieldJellyfinToken is the credential field holding the access token.
	FieldJellyfinToken = "token"
	// ExtraJellyfinUser is the extra detail holding the user's ID.
	ExtraJellyfinUser = "userId"
	// ExtraJellyfinDevice is the extra detail holding gofi's device ID on the server.
	ExtraJellyfinDevice = "deviceId"
)

// ErrMissingDetails is returned for a source whose stored details are incomplete.
var ErrMissingDetails = errors.New("source details are missing (remove and add the source again)")

var (
	_ Server          = (*jellyfinServer)(nil)
	_ search.Searcher = (*jellyfinServer)(nil)
)

// newJellyfinServer builds a Jellyfin server from an account's token and details.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - client: the HTTP client.
//
// Returns:
//   - *jellyfinServer: the server.
//   - error: [ErrMissingDetails], or a bad URL.
func newJellyfinServer(
	acct *accounts.Account, fields map[string]secrets.Secret, client *http.Client,
) (*jellyfinServer, error) {
	token := fields[FieldJellyfinToken]
	userID, deviceID := acct.Extra[ExtraJellyfinUser], acct.Extra[ExtraJellyfinDevice]

	if token.Empty() || userID == "" || deviceID == "" {
		return nil, fmt.Errorf("%s: %w", acct.Name, ErrMissingDetails)
	}

	jf, err := jellyfin.New(acct.URL, deviceID, token, client)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &jellyfinServer{client: jf, userID: userID, key: Key(acct)}, nil
}

// AlbumTracks returns an album's tracks, by disc and then by track. Each track's Ref is its
// item ID.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album's item ID.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: [jellyfin.ErrNotFound] for an empty album ID, which sends no request, or the call
//     failure.
func (s *jellyfinServer) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, err := s.client.AlbumTracks(ctx, s.userID, album)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return playable(items, s.track), nil
}

// Albums returns one page of the user's albums, the most recently added first. When
// query.Artist is set, the page holds only that album artist's albums.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page, whose Artist is an artist's item ID, or "" for every album.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, and how many the listing holds.
//   - error: [ErrBadAlbumQuery], or the call failure.
func (s *jellyfinServer) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	err := checkAlbumQuery(query)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Albums(ctx, s.userID, query.Offset, query.Limit, query.Artist)
	if err != nil {
		return sources.Page[sources.Album]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Page[sources.Album]{Items: each(items, s.album), Total: total}, nil
}

// Describe checks the server and the token.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: "jellyfin".
//   - error: the call failure, such as a revoked token.
func (s *jellyfinServer) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, err := s.client.Info(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return KindJellyfin, nil
}

// Page returns one page of the user's songs.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - offset: how many songs to skip.
//   - size: the page size.
//
// Returns:
//   - []library.Track: the songs as tracks.
//   - error: the request failure.
func (s *jellyfinServer) Page(ctx context.Context, offset, size int) ([]library.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	songs, err := s.client.Songs(ctx, s.userID, offset, size)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	tracks := make([]library.Track, 0, len(songs))
	for i := range songs {
		tracks = append(tracks, jellyfinTrack(&songs[i]))
	}

	return tracks, nil
}

// Paging returns the default paging, since the server answers page requests in parallel.
//
// Returns:
//   - Paging: the paging.
func (s *jellyfinServer) Paging() Paging {
	return Paging{Size: pageSize, Workers: workers}
}

// Scan reports nothing: Jellyfin offers no scan time to ordinary users, so every sync fetches
// the whole library and writes only what changed.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - ScanState: always empty.
//   - error: always nil.
func (s *jellyfinServer) Scan(_ context.Context) (ScanState, error) {
	return ScanState{LastScan: "", Scanning: false}, nil
}

// Search finds the user's album artists, albums and tracks whose names match query. The client
// sends its three requests at once.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - limit: the most artists, albums and tracks to return. Below 1 sends no request.
//
// Returns:
//   - sources.Results: the matches, in the server's order of relevance.
//   - error: the first call failure.
func (s *jellyfinServer) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	artists, albums, tracks, err := s.client.Search(ctx, s.userID, query, limit)
	if err != nil {
		return sources.Results{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Results{
		Artists: each(artists, s.artist),
		Albums:  each(albums, s.album),
		Tracks:  playable(tracks, s.track),
	}, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *jellyfinServer) Source() sources.Source { //nolint:ireturn // The Server interface returns it.
	return jellyfin.NewSource(s.client, s.userID)
}

// album turns an album item into a listed album. Its track count is unknown, because Jellyfin
// counts an album's disc folders, not its tracks, as its children.
//
// Parameters:
//   - item: the album item.
//
// Returns:
//   - sources.Album: the album, whose Ref is its item ID.
func (s *jellyfinServer) album(item *jellyfin.Item) sources.Album {
	return sources.Album{
		Source: s.key, Ref: item.ID, Title: item.Name,
		Artist: cmp.Or(item.AlbumArtist, strings.Join(item.Artists, ", ")),
		Year:   item.ProductionYear, Tracks: 0, Duration: item.Length(),
	}
}

// artist turns an artist item into a listed artist. Jellyfin does not count an artist's albums
// in a search.
//
// Parameters:
//   - item: the artist item.
//
// Returns:
//   - sources.Artist: the artist, whose Ref is its item ID.
func (s *jellyfinServer) artist(item *jellyfin.Item) sources.Artist {
	return sources.Artist{Source: s.key, Ref: item.ID, Name: item.Name, Albums: 0}
}

// track turns an audio item into a listed track.
//
// Parameters:
//   - item: the audio item.
//
// Returns:
//   - sources.Track: the track, whose Ref is its item ID.
//   - bool: whether the item can be played, which takes an ID.
func (s *jellyfinServer) track(item *jellyfin.Item) (sources.Track, bool) {
	return sources.Track{
		Source: s.key, Ref: item.ID, Title: item.Name, Artist: jellyfinArtist(item), Album: item.Album,
		Year: item.ProductionYear, Duration: item.Length(),
	}, item.ID != ""
}

// jellyfinArtist returns an audio item's artists, joined, or its album artist when it names
// none.
//
// Parameters:
//   - song: the audio item.
//
// Returns:
//   - string: the artist.
func jellyfinArtist(song *jellyfin.Song) string {
	return cmp.Or(strings.Join(song.Artists, ", "), song.AlbumArtist)
}

// jellyfinTrack turns an audio item into a library track.
//
// Parameters:
//   - song: the item.
//
// Returns:
//   - library.Track: the track, without the source fields that SyncSource sets.
func jellyfinTrack(song *jellyfin.Song) library.Track {
	genre := ""
	if len(song.Genres) > 0 {
		genre = song.Genres[0]
	}

	return library.Track{
		ModTime:     song.Added(),
		Path:        "",
		Root:        "",
		Ref:         song.ID,
		Title:       song.Name,
		Artist:      jellyfinArtist(song),
		Album:       song.Album,
		AlbumArtist: song.AlbumArtist,
		Genre:       genre,
		Codec:       audio.CodecForName("." + song.Container).String(),
		ID:          0,
		SourceID:    0,
		Size:        0,
		Duration:    song.Length(),
		TrackNo:     song.IndexNumber,
		DiscNo:      song.ParentIndexNumber,
		Year:        song.ProductionYear,
	}
}
