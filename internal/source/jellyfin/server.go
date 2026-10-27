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
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/search"
)

// server is a Jellyfin server, seen as one user.
type server struct {
	// client calls the server.
	client *Client
	// userID is the user whose library is browsed, searched and played.
	userID string
	// key is the source key the server's artists, albums and tracks carry.
	key string
	// containers are the formats the server sends as they are, for its playback source.
	containers string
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
	_ accounts.Opener      = Open
	_ accounts.Opener      = OpenWithFFmpeg
	_ source.Server        = (*server)(nil)
	_ search.KindSearcher  = (*server)(nil)
	_ source.ArtistBrowser = (*server)(nil)
	_ source.TrackBrowser  = (*server)(nil)
)

// Open builds a Jellyfin server from an account's credential fields, without contacting it. It
// is the [accounts.Opener] for [accounts.KindJellyfin] while ffmpeg is not installed: the server
// sends the formats gofi decodes itself as they are and transcodes the rest to MP3.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - _: the secrets store, which a Jellyfin server does not need.
//   - client: the HTTP client.
//
// Returns:
//   - source.Server: the server.
//   - error: [accounts.ErrMissingDetails], or a bad URL.
//
//nolint:ireturn // Open is an accounts.Opener, which returns the source.Server contract.
func Open(
	acct *accounts.Account, fields map[string]secrets.Secret, _ secrets.Store, client *http.Client,
) (source.Server, error) {
	server, err := newServer(acct, fields, client, streamContainers)
	if err != nil {
		return nil, err
	}

	return server, nil
}

// OpenWithFFmpeg builds a Jellyfin server as [Open] does, for gofi with ffmpeg installed: the
// server also sends the formats ffmpeg decodes as they are, such as ALAC and WavPack.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - _: the secrets store, which a Jellyfin server does not need.
//   - client: the HTTP client.
//
// Returns:
//   - source.Server: the server.
//   - error: [accounts.ErrMissingDetails], or a bad URL.
//
//nolint:ireturn // OpenWithFFmpeg is an accounts.Opener, which returns the source.Server contract.
func OpenWithFFmpeg(
	acct *accounts.Account, fields map[string]secrets.Secret, _ secrets.Store, client *http.Client,
) (source.Server, error) {
	server, err := newServer(acct, fields, client, ffmpegContainers)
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
//   - containers: the formats the server sends as they are.
//
// Returns:
//   - *server: the server.
//   - error: [accounts.ErrMissingDetails], or a bad URL.
func newServer(
	acct *accounts.Account, fields map[string]secrets.Secret, client *http.Client, containers string,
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

	return &server{client: jf, userID: userID, key: acct.Key(), containers: containers}, nil
}

// AlbumTracks returns an album's tracks, by disc and then by track. Each track's Ref is its
// item ID.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album's item ID.
//
// Returns:
//   - []media.Track: the tracks.
//   - error: [ErrNotFound] for an empty album ID, which sends no request, or the call
//     failure.
func (s *server) AlbumTracks(ctx context.Context, album string) ([]media.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, err := s.client.AlbumTracks(ctx, s.userID, album)
	if err != nil {
		return nil, err
	}

	return media.Playable(items, s.track), nil
}

// Albums returns one page of the user's albums, in the order query.Sort names, one of
// [AlbumSorts]. When query.Artist is set, the page holds only that album artist's albums, which
// the server sorts in the same order. A random listing holds one sample, as
// [media.SortRandom] describes. The most played order reads each album's own play count.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page, whose Artist is an artist's item ID, or "" for every album.
//
// Returns:
//   - media.Page[media.Album]: the albums, and how many the listing or a random sample
//     holds.
//   - error: [media.ErrBadAlbumQuery] or [media.ErrUnsupportedSort] before any call, or the call
//     failure.
func (s *server) Albums(ctx context.Context, query media.AlbumQuery) (media.Page[media.Album], error) {
	err := media.CheckAlbumQuery(query)
	if err != nil {
		return media.Page[media.Album]{}, err
	}

	if media.PastSample(query) {
		return media.AfterSample(), nil
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Albums(ctx, s.userID, query)
	if err != nil {
		return media.Page[media.Album]{}, err
	}

	if query.Sort == media.SortRandom {
		return media.Sample(media.Convert(items, s.album)), nil
	}

	return media.Page[media.Album]{Items: media.Convert(items, s.album), Total: total}, nil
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
//   - source.Seekable: the source.
func (s *server) Source() source.Seekable { //nolint:ireturn // The source.Server interface returns it.
	return &Source{client: s.client, userID: s.userID, containers: s.containers}
}

// album turns an album item into a listed album. Its track count is unknown, because Jellyfin
// counts an album's disc folders, not its tracks, as its children.
//
// Parameters:
//   - item: the album item.
//
// Returns:
//   - media.Album: the album, whose Ref is its item ID.
func (s *server) album(item *Item) media.Album {
	return media.Album{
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
//   - media.Artist: the artist, whose Ref is its item ID.
func (s *server) artist(item *Item) media.Artist {
	return media.Artist{Source: s.key, Ref: item.ID, Name: item.Name, Albums: item.AlbumCount}
}

// track turns an audio item into a listed track.
//
// Parameters:
//   - item: the audio item.
//
// Returns:
//   - media.Track: the track, whose Ref is its item ID and whose AlbumRef is its album's.
//   - bool: whether the item can be played, which takes an ID.
func (s *server) track(item *Item) (media.Track, bool) {
	stream := item.AudioStream()

	return media.Track{
		Source: s.key, Ref: item.ID, Title: item.Name, Artist: fakeArtist(item), Album: item.Album,
		AlbumRef: item.AlbumID, Genre: item.Genre(),
		Format: media.Format{
			Codec: item.Codec(), BitDepth: stream.BitDepth, SampleRate: stream.SampleRate, Bitrate: item.Kbps(),
		},
		Gain: media.NewGain(item.NormalizationGain, nil, item.AlbumNormalizationGain, nil),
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
