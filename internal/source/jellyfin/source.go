// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// player plays one user's songs from one server. Each stream is read ahead on its own
// goroutine, so the audio thread never waits on the network.
type player struct {
	// client calls the server.
	client *api.Client
	// userID is the user whose songs play.
	userID string
	// containers are the formats the server sends as they are. It transcodes the rest to MP3.
	containers string
}

// server is a Jellyfin server, seen as one user.
type server struct {
	// client calls the server.
	client *api.Client
	// userID is the user whose library is browsed, searched and played.
	userID string
	// key is the source key the server's artists, albums and tracks carry.
	key string
	// containers are the formats the server sends as they are, for its playback source.
	containers string
}

// Jellyfin source details.
const (
	// fieldToken is the credential field holding the access token.
	fieldToken = "token"
	// extraUser is the extra detail holding the user's ID.
	extraUser = "userId"
	// extraDevice is the extra detail holding gofi's device ID on the server.
	extraDevice = "deviceId"
)

// errUnknownFormat is returned for a stream whose media type gofi cannot decode.
var errUnknownFormat = errors.New("unknown audio format")

var _ source.Source = (*player)(nil)

var (
	_ source.Server        = (*server)(nil)
	_ source.ArtistBrowser = (*server)(nil)
	_ source.TrackBrowser  = (*server)(nil)
)

// Open streams a song.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the item ID.
//
// Returns:
//   - *audio.Stream: the stream, read ahead, named so its extension gives the codec.
//   - error: an error for a stream whose media type gofi cannot decode, or the stream failure.
func (s *player) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	containers := s.containers

	stream, err := s.client.Stream(ctx, s.userID, ref, containers)
	if err != nil {
		return nil, err
	}

	codec := audio.CodecForMIME(stream.ContentType)
	if codec == audio.CodecUnknown {
		_ = stream.Body.Close()

		return nil, fmt.Errorf("%w: %q", errUnknownFormat, stream.ContentType)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return s.client.StreamFrom(ctx, s.userID, ref, containers, first)
	}
	resume := readahead.Resume{Refetch: refetch, Start: 0}
	body := readahead.Open(ctx, stream.Body, resume, readahead.LimitFor(codec))

	return &audio.Stream{Body: body, Redial: nil, Live: nil, Codec: codec, Path: "", Start: 0, Length: 0}, nil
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
	token := fields[fieldToken]
	userID, deviceID := acct.Extra[extraUser], acct.Extra[extraDevice]

	if token.Empty() || userID == "" || deviceID == "" {
		return nil, fmt.Errorf("%s: %w", acct.Name, accounts.ErrMissingDetails)
	}

	jf, err := api.New(acct.URL, deviceID, token, client)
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
//   - []catalog.Track: the tracks.
//   - error: [api.ErrNotFound] for an empty album ID, which sends no request. Otherwise the call
//     failure.
func (s *server) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	return s.tracksOf(ctx, album, s.client.AlbumTracks)
}

// Albums returns one page of the user's albums in the order query.Sort names, one of
// [AlbumSorts]. When the query's Artist is set, the page has only that album artist's albums,
// which the server sorts in the same order. A random listing is one sample, as
// [catalog.SortRandom] describes. The most played order reads each album's own play count.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page, whose Artist is an artist's item ID, or "" for every album.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many are in the listing or in a random
//     sample.
//   - error: [catalog.ErrBadAlbumQuery] or [catalog.ErrUnsupportedSort] before any call, or the call
//     failure.
func (s *server) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	err := catalog.CheckAlbumQuery(query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	if catalog.PastSample(query) {
		return catalog.AfterSample(), nil
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Albums(ctx, s.userID, query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	if query.Sort == catalog.SortRandom {
		return catalog.Sample(catalog.Convert(items, s.album)), nil
	}

	return catalog.Page[catalog.Album]{Items: catalog.Convert(items, s.album), Total: total}, nil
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

// Forget drops nothing, since the server reads each listing in one request and keeps no
// lookups between requests.
func (*server) Forget() {}

// Marker returns how many albums and tracks the server holds with the newest of each, which
// change when music is added or removed. The server reports no time its library last changed, so a
// change to the tags of music it already held leaves the marker as it is.
//
// Parameters:
//   - ctx: bounds the two requests, within the API timeout.
//
// Returns:
//   - string: the marker.
//   - error: the call failure.
func (s *server) Marker(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	albums, albumTotal, err := s.client.Albums(ctx, s.userID, catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: catalog.SortAdded, Reversed: false,
	})
	if err != nil {
		return "", err
	}

	tracks, trackTotal, err := s.client.Tracks(ctx, s.userID, &catalog.TrackQuery{
		Offset: 0, Limit: 1, Sort: catalog.TrackAdded, Reversed: false,
	})
	if err != nil {
		return "", err
	}

	marker := strconv.Itoa(albumTotal) + "/" + strconv.Itoa(trackTotal)

	var markerSb239 strings.Builder

	for _, newest := range [][]api.Item{albums, tracks} {
		if len(newest) > 0 {
			markerSb239.WriteString("/" + newest[0].ID)
		}
	}

	marker += markerSb239.String()

	return marker, nil
}

// Source returns the playback source.
//
// Returns:
//   - source.Seekable: the source.
func (s *server) Source() source.Seekable { //nolint:ireturn // The source.Server interface returns it.
	return &player{client: s.client, userID: s.userID, containers: s.containers}
}

// album turns an album item into a listed album. Its track count is unknown, because Jellyfin
// counts an album's disc folders, not its tracks, as its children.
//
// Parameters:
//   - item: the album item.
//
// Returns:
//   - catalog.Album: the album, whose Ref is its item ID.
func (s *server) album(item *api.Item) catalog.Album {
	return catalog.Album{
		Source: s.key, Ref: item.ID, Title: item.Name, SortTitle: item.SortName,
		Artist: cmp.Or(item.AlbumArtist, strings.Join(item.Artists, ", ")), ArtistRef: item.AlbumArtistID(),
		Genre: item.Genre(), Added: item.Added(), Year: item.ProductionYear, Tracks: 0, Duration: item.Length(),
	}
}

// artist turns an artist item into a listed artist. Its album count is 0 unless the server
// sends one, which it does not for the searches and listings gofi asks for.
//
// Parameters:
//   - item: the artist item.
//
// Returns:
//   - catalog.Artist: the artist, whose Ref is its item ID.
func (s *server) artist(item *api.Item) catalog.Artist {
	return catalog.Artist{Source: s.key, Ref: item.ID, Name: item.Name, Albums: item.AlbumCount}
}

// track turns an audio item into a listed track.
//
// Parameters:
//   - item: the audio item.
//
// Returns:
//   - catalog.Track: the track, whose Ref is its item ID and whose AlbumRef is its album's.
//   - bool: whether the item can be played, which takes an ID.
func (s *server) track(item *api.Item) (catalog.Track, bool) {
	stream := item.AudioStream()

	return catalog.Track{
		Source: s.key, Ref: item.ID, Title: item.Name, Artist: fakeArtist(item), ArtistRef: item.AlbumArtistID(),
		Album: item.Album, AlbumRef: item.AlbumID, Genre: item.Genre(),
		Format: audio.Format{
			Codec: item.Codec(), BitDepth: stream.BitDepth, SampleRate: stream.SampleRate, Bitrate: item.Kbps(),
		},
		Gain: audio.NewGain(item.NormalizationGain, nil, item.AlbumNormalizationGain, nil),
		Year: item.ProductionYear, Disc: item.ParentIndexNumber, Number: item.IndexNumber,
		Duration: item.Length(),
	}, item.ID != ""
}

// tracksOf returns the playable tracks of an album or a playlist, as list reads them for the
// user within the API timeout.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the album's or the playlist's item ID.
//   - list: the client call that reads the items of id for a user.
//
// Returns:
//   - []catalog.Track: the playable tracks.
//   - error: the call failure.
func (s *server) tracksOf(
	ctx context.Context, id string, list func(ctx context.Context, userID, id string) ([]api.Item, error),
) ([]catalog.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, err := list(ctx, s.userID, id)
	if err != nil {
		return nil, err
	}

	return catalog.Playable(items, s.track), nil
}

// fakeArtist returns an audio item's artists, joined, or its album artist when it names
// none.
//
// Parameters:
//   - item: the audio item.
//
// Returns:
//   - string: the artist.
func fakeArtist(item *api.Item) string {
	return cmp.Or(strings.Join(item.Artists, ", "), item.AlbumArtist)
}
