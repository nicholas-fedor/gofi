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
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
)

// jellyfinServer is a Jellyfin server, seen as one user.
type jellyfinServer struct {
	// client calls the server.
	client *jellyfin.Client
	// userID is the user whose library is browsed, searched and played.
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
	_ sources.Server        = (*jellyfinServer)(nil)
	_ search.KindSearcher   = (*jellyfinServer)(nil)
	_ sources.ArtistBrowser = (*jellyfinServer)(nil)
	_ sources.TrackBrowser  = (*jellyfinServer)(nil)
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

	return &jellyfinServer{client: jf, userID: userID, key: acct.Key()}, nil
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
func (s *jellyfinServer) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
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
		return sources.Page[sources.Album]{}, err //nolint:wrapcheck // The caller names the source.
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
func (s *jellyfinServer) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, err := s.client.Info(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return accounts.KindJellyfin, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *jellyfinServer) Source() sources.Source { //nolint:ireturn // The sources.Server interface returns it.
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
func (s *jellyfinServer) artist(item *jellyfin.Item) sources.Artist {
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
func (s *jellyfinServer) track(item *jellyfin.Item) (sources.Track, bool) {
	stream := item.AudioStream()

	return sources.Track{
		Source: s.key, Ref: item.ID, Title: item.Name, Artist: jellyfinArtist(item), Album: item.Album,
		AlbumRef: item.AlbumID, Genre: item.Genre(),
		Format: playback.Format{
			Codec: item.Codec(), BitDepth: stream.BitDepth, SampleRate: stream.SampleRate, Bitrate: item.Kbps(),
		},
		Gain: playback.NewGain(item.NormalizationGain, nil, item.AlbumNormalizationGain, nil),
		Year: item.ProductionYear, Disc: item.ParentIndexNumber, Number: item.IndexNumber,
		Duration: item.Length(),
	}, item.ID != ""
}

// jellyfinArtist returns an audio item's artists, joined, or its album artist when it names
// none.
//
// Parameters:
//   - item: the audio item.
//
// Returns:
//   - string: the artist.
func jellyfinArtist(item *jellyfin.Item) string {
	return cmp.Or(strings.Join(item.Artists, ", "), item.AlbumArtist)
}
