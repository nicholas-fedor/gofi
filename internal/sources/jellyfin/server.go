// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// server is a Jellyfin server, seen as one user.
type server struct {
	// client calls the server.
	client *Client
	// userID is the user whose library is browsed, searched and played.
	userID string
	// key is the source key the server's artists, albums and tracks carry.
	key string
}

// Jellyfin source details.
const (
	// FieldToken is the credential field holding the access token.
	FieldToken = "token"
	// ExtraUser is the extra detail holding the user's ID.
	ExtraUser = "userId"
	// ExtraDevice is the extra detail holding gofi's device ID on the server.
	ExtraDevice = "deviceId"
)

var (
	_ accounts.Opener       = Open
	_ sources.Server        = (*server)(nil)
	_ search.KindSearcher   = (*server)(nil)
	_ sources.ArtistBrowser = (*server)(nil)
	_ sources.TrackBrowser  = (*server)(nil)
)

// Open builds a Jellyfin server from an account's credential fields, without contacting it. It
// is the [accounts.Opener] for [accounts.KindJellyfin].
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - _: the secrets store, which a Jellyfin server does not need.
//   - client: the HTTP client.
//
// Returns:
//   - sources.Server: the server.
//   - error: [accounts.ErrMissingDetails], or a bad URL.
//
//nolint:ireturn // Open is an accounts.Opener, which returns the sources.Server contract.
func Open(
	acct *accounts.Account, fields map[string]secrets.Secret, _ secrets.Store, client *http.Client,
) (sources.Server, error) {
	server, err := newServer(acct, fields, client)
	if err != nil {
		return nil, err
	}

	return server, nil
}

// newServer builds a Jellyfin server from an account's token and details.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - client: the HTTP client.
//
// Returns:
//   - *server: the server.
//   - error: [accounts.ErrMissingDetails], or a bad URL.
func newServer(
	acct *accounts.Account, fields map[string]secrets.Secret, client *http.Client,
) (*server, error) {
	token := fields[FieldToken]
	userID, deviceID := acct.Extra[ExtraUser], acct.Extra[ExtraDevice]

	if token.Empty() || userID == "" || deviceID == "" {
		return nil, fmt.Errorf("%s: %w", acct.Name, accounts.ErrMissingDetails)
	}

	jf, err := New(acct.URL, deviceID, token, client)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &server{client: jf, userID: userID, key: acct.Key()}, nil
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
//   - error: [ErrNotFound] for an empty album ID, which sends no request, or the call
//     failure.
func (s *server) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, err := s.client.AlbumTracks(ctx, s.userID, album)
	if err != nil {
		return nil, err
	}

	return listing.Playable(items, s.track), nil
}

// Albums returns one page of the user's albums, in the order query.Sort names, one of
// [AlbumSorts]. When query.Artist is set, the page holds only that album artist's albums, which
// the server sorts in the same order. A random listing holds one sample, as
// [sources.SortRandom] describes. The most played order reads each album's own play count.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page, whose Artist is an artist's item ID, or "" for every album.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, and how many the listing or a random sample
//     holds.
//   - error: [sources.ErrBadAlbumQuery] or [sources.ErrUnsupportedSort] before any call, or the call
//     failure.
func (s *server) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	err := listing.CheckAlbumQuery(query)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	if listing.PastSample(query) {
		return listing.AfterSample(), nil
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Albums(ctx, s.userID, query)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	if query.Sort == sources.SortRandom {
		return listing.Sample(listing.Convert(items, s.album)), nil
	}

	return sources.Page[sources.Album]{Items: listing.Convert(items, s.album), Total: total}, nil
}

// Describe checks the server and the token.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: "jellyfin".
//   - error: the call failure, such as a revoked token.
func (s *server) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, err := s.client.Info(ctx)
	if err != nil {
		return "", err
	}

	return accounts.KindJellyfin, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *server) Source() sources.Source { //nolint:ireturn // The sources.Server interface returns it.
	return NewSource(s.client, s.userID)
}

// album turns an album item into a listed album. Its track count is unknown, because Jellyfin
// counts an album's disc folders, not its tracks, as its children.
//
// Parameters:
//   - item: the album item.
//
// Returns:
//   - sources.Album: the album, whose Ref is its item ID.
func (s *server) album(item *Item) sources.Album {
	return sources.Album{
		Source: s.key, Ref: item.ID, Title: item.Name,
		Artist: cmp.Or(item.AlbumArtist, strings.Join(item.Artists, ", ")),
		Genre:  item.Genre(), Added: item.Added(), Year: item.ProductionYear, Tracks: 0, Duration: item.Length(),
	}
}

// artist turns an artist item into a listed artist. Its album count is 0 unless the server
// sends one, which it does not for the searches and listings gofi asks for.
//
// Parameters:
//   - item: the artist item.
//
// Returns:
//   - sources.Artist: the artist, whose Ref is its item ID.
func (s *server) artist(item *Item) sources.Artist {
	return sources.Artist{Source: s.key, Ref: item.ID, Name: item.Name, Albums: item.AlbumCount}
}

// track turns an audio item into a listed track.
//
// Parameters:
//   - item: the audio item.
//
// Returns:
//   - sources.Track: the track, whose Ref is its item ID and whose AlbumRef is its album's.
//   - bool: whether the item can be played, which takes an ID.
func (s *server) track(item *Item) (sources.Track, bool) {
	stream := item.AudioStream()

	return sources.Track{
		Source: s.key, Ref: item.ID, Title: item.Name, Artist: fakeArtist(item), Album: item.Album,
		AlbumRef: item.AlbumID, Genre: item.Genre(),
		Format: playback.Format{
			Codec: item.Codec(), BitDepth: stream.BitDepth, SampleRate: stream.SampleRate, Bitrate: item.Kbps(),
		},
		Gain: playback.NewGain(item.NormalizationGain, nil, item.AlbumNormalizationGain, nil),
		Year: item.ProductionYear, Disc: item.ParentIndexNumber, Number: item.IndexNumber,
		Duration: item.Length(),
	}, item.ID != ""
}

// fakeArtist returns an audio item's artists, joined, or its album artist when it names
// none.
//
// Parameters:
//   - item: the audio item.
//
// Returns:
//   - string: the artist.
func fakeArtist(item *Item) string {
	return cmp.Or(strings.Join(item.Artists, ", "), item.AlbumArtist)
}
