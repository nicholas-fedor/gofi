// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// player plays songs from one server. Each stream is read ahead on its own goroutine, so the audio
// thread never waits on the network. A song seeks by opening again partway through.
type player struct {
	// client calls the server.
	client *api.Client
	// extensions records the server's OpenSubsonic extensions, such as whether it starts a
	// transcode partway through.
	extensions *extensions
}

// server is a Subsonic-compatible server, such as Navidrome.
type server struct {
	// joined is when gofi connected to the server of a source that was edited, or the zero time for a source that
	// never was. A play from before then may be of a song on another server.
	joined time.Time
	// client calls the server.
	client *api.Client
	// extensions records the OpenSubsonic extensions the server supports, which its player shares.
	extensions *extensions
	// openSubsonic records whether the last successful ping reported the OpenSubsonic extensions,
	// or holds nil before any ping succeeded.
	openSubsonic atomic.Pointer[bool]
	// covers maps the ID of each listed playlist to the cover art ID the listing gave it when the
	// two differ. The cover art fetch then finds a playlist's cover by its Ref.
	covers map[string]string
	// articles returns the articles names sort without where gofi sorts an artist's albums.
	articles func() catalog.Articles
	// artists keeps the server's artist index between pages, since getArtists answers with the
	// whole index at once.
	artists cache.Kept[[]api.Artist]
	// key is the source key the server's artists, albums, playlists, and tracks carry.
	key string
	// user is the user name the source signs in with, or "" for one that signs in with an API key.
	user string
	// mu guards covers.
	mu sync.Mutex
}

// subsonicPage is the most albums one getAlbumList2 call returns, and the most songs one search3
// call returns. Servers cut a larger size down to it, and a larger page takes several calls.
const subsonicPage = 500

// oldestDecade is the first year of the oldest decade the decade menu of a Subsonic server lists.
const oldestDecade = 1950

// errUnknownFormat is returned for a stream whose media type gofi cannot decode.
var errUnknownFormat = errors.New("unknown audio format")

var _ source.Source = (*player)(nil)

var (
	_ source.Server          = (*server)(nil)
	_ source.ArtistBrowser   = (*server)(nil)
	_ source.TrackBrowser    = (*server)(nil)
	_ source.PlaylistBrowser = (*server)(nil)
)

// newPlayer returns a source that plays from client's server.
//
// Parameters:
//   - client: the server's client.
//   - supported: the record of the server's extensions.
//
// Returns:
//   - *player: the source's player.
func newPlayer(client *api.Client, supported *extensions) *player {
	return &player{client: client, extensions: supported}
}

// Open streams a song.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the song ID.
//
// Returns:
//   - *audio.Stream: the stream, read ahead, named so its extension gives the codec.
//   - error: an error for a stream whose media type gofi cannot decode, or the stream failure.
func (s *player) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	stream, err := s.client.Stream(ctx, ref)
	if err != nil {
		return nil, err
	}

	codec := audio.CodecForMIME(stream.ContentType)
	if codec == audio.CodecUnknown {
		_ = stream.Body.Close()

		return nil, fmt.Errorf("%w: %q", errUnknownFormat, stream.ContentType)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return s.client.FileRange(ctx, ref, first, -1)
	}
	resume := readahead.Resume{Refetch: refetch, Start: 0}
	body := readahead.Open(ctx, stream.Body, resume, readahead.LimitFor(codec))

	return &audio.Stream{Body: body, Redial: nil, Live: nil, Codec: codec, Path: "", Start: 0, Length: 0}, nil
}

// newServer builds a Subsonic server from an account's credential fields.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - client: the HTTP client.
//
// Returns:
//   - *server: the server.
//   - error: missing credentials or a bad URL.
func newServer(
	acct *accounts.Account, fields map[string]secrets.Secret, client *http.Client,
) (*server, error) {
	auth, err := api.AuthFromFields(acct.User, fields)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	sub, err := api.New(acct.URL, auth, client)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	var joined time.Time

	if acct.Revision > 0 {
		joined = time.Now()
	}

	return &server{
		client: sub, extensions: newExtensions(sub), openSubsonic: atomic.Pointer[bool]{}, covers: map[string]string{},
		artists: cache.Kept[[]api.Artist]{}, key: acct.Key(), user: acct.User, joined: joined,
		articles: catalog.DefaultArticles, mu: sync.Mutex{},
	}, nil
}

// AlbumTracks returns an album's songs in the server's order, which is by disc and then by track,
// each with its song ID as its Ref.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album ID.
//
// Returns:
//   - []catalog.Track: the songs as tracks.
//   - error: [api.ErrNotFound] for an album the server does not have, or the call failure.
func (s *server) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	return songTracks(ctx, s, album, s.client.Album)
}

// Describe pings the server, and records whether it reports the OpenSubsonic extensions.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: the server software, such as "navidrome", or "".
//   - error: the ping failure.
func (s *server) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	server, err := s.ping(ctx)
	if err != nil {
		return "", err
	}

	return server.Type, nil
}

// Forget drops the artist index the server keeps, so its next listing of artists asks for it again.
func (s *server) Forget() {
	s.artists.Forget()
}

// Marker returns when the server last scanned its library and how many items the scan counted,
// through getScanStatus. Navidrome says when, and another server's marker is its count alone.
//
// Some servers say nothing of their library. They lack getScanStatus, refuse it to the user, or count nothing
// between scans.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: the marker, or "" from a server that says nothing of its library.
//   - error: [source.ErrLibraryBusy] while the server scans, or the call failure.
func (s *server) Marker(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	status, err := s.client.ScanStatus(ctx)
	kind := cause.Of(err)

	switch {
	case kind == cause.NotFound, kind == cause.Forbidden:
		return "", nil
	case err != nil:
		return "", err
	case status.Scanning:
		return "", source.ErrLibraryBusy
	case status.LastScan == "" && status.Count == 0:
		return "", nil
	default:
		return status.LastScan + "/" + strconv.Itoa(status.Count), nil
	}
}

// Search finds the artists, albums, and songs that match a query, through one search3 call that
// requests up to the limit of each.
//
// A search of one kind requests up to the limit of that kind and none of the others. A search of
// playlists sends no call, because search3 finds no playlists.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the words to match, or a blank query to send no request.
//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
//   - limit: the most artists, albums, and songs to return, at most 500 of each.
//
// Returns:
//   - catalog.Results: the matches, in the server's order.
//   - error: the call failure.
func (s *server) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	switch kind {
	case catalog.KindArtists:
		return s.searchCounts(ctx, query, limit, 0, 0)
	case catalog.KindAlbums:
		return s.searchCounts(ctx, query, 0, limit, 0)
	case catalog.KindTracks:
		return s.searchCounts(ctx, query, 0, 0, limit)
	case catalog.KindPlaylists:
		return catalog.Results{}, nil
	case catalog.KindAll:
		return s.searchCounts(ctx, query, limit, limit, limit)
	default:
		return s.searchCounts(ctx, query, limit, limit, limit)
	}
}

// Source returns the playback source.
//
// Returns:
//   - source.Seekable: the source.
func (s *server) Source() source.Seekable { //nolint:ireturn // The source.Server interface returns it.
	return newPlayer(s.client, s.extensions)
}

// album turns an album into a listed album.
//
// Parameters:
//   - album: the album as the server describes it.
//
// Returns:
//   - catalog.Album: the album. Its Ref is its ID and its ArtistRef is its artist's.
func (s *server) album(album *api.Album) catalog.Album {
	return catalog.Album{
		Source: s.key, Ref: album.ID, Title: album.Name, SortTitle: album.SortName, Artist: album.Artist,
		ArtistRef: album.ArtistID, Genre: album.Genre, Added: album.Added(), Year: album.Year, Tracks: album.SongCount,
		Duration: album.Length(),
	}
}

// artist turns an artist into a listed artist.
//
// Parameters:
//   - artist: the artist as the server describes it.
//
// Returns:
//   - catalog.Artist: the artist, whose Ref is its ID.
func (s *server) artist(artist *api.Artist) catalog.Artist {
	return catalog.Artist{Source: s.key, Ref: artist.ID, Name: artist.Name, Albums: artist.AlbumCount}
}

// ping pings the server and records whether it reports the OpenSubsonic extensions, unless the ping
// fails.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - api.Software: what the server reports.
//   - error: the ping failure.
func (s *server) ping(ctx context.Context) (api.Software, error) {
	server, err := s.client.Ping(ctx)
	if err != nil {
		return api.Software{}, err
	}

	s.openSubsonic.Store(new(server.OpenSubsonic))

	return server, nil
}

// searchCounts finds the artists, albums, and songs that match a query through one search3 call.
// The call requests up to a count of each kind, and a count of 0 requests none of that kind.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the words to match.
//   - artists: the most artists to return.
//   - albums: the most albums to return.
//   - songs: the most songs to return.
//
// Returns:
//   - catalog.Results: the matches, in the server's order.
//   - error: the call failure.
func (s *server) searchCounts(
	ctx context.Context, query string, artists, albums, songs int,
) (catalog.Results, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	found, err := s.client.Search(ctx, query, artists, albums, songs)
	if err != nil {
		return catalog.Results{}, err
	}

	return catalog.Results{
		Artists:   catalog.Convert(found.Artists, s.artist),
		Albums:    catalog.Convert(found.Albums, s.album),
		Tracks:    catalog.Playable(found.Songs, s.track),
		Playlists: nil,
	}, nil
}

// track turns a song into a listed track.
//
// Parameters:
//   - song: the song.
//
// Returns:
//   - catalog.Track: the track. Its Ref is the song ID and its AlbumRef is its album's ID.
//   - bool: whether the song can be played, which takes an ID.
func (s *server) track(song *api.Song) (catalog.Track, bool) {
	return catalog.Track{
		Source: s.key, Ref: song.ID, Title: song.Title, Artist: song.Artist, ArtistRef: song.AlbumArtistID(),
		Album: song.Album, AlbumRef: song.AlbumID, Genre: song.Genre,
		Format: audio.Format{
			Codec: song.Codec(), BitDepth: song.BitDepth, SampleRate: song.SamplingRate, Bitrate: max(song.BitRate, 0),
		},
		Gain: audio.NewGain(song.ReplayGain.TrackGain, song.ReplayGain.TrackPeak, song.ReplayGain.AlbumGain,
			song.ReplayGain.AlbumPeak),
		Year: song.Year, Disc: song.DiscNumber, Number: song.Track, Duration: song.Length(),
	}, song.ID != ""
}

// songTracks returns the playable songs of an album or a playlist.
//
// Parameters:
//   - ctx: bounds the call.
//   - srv: the server whose songs are listed.
//   - id: the album's or the playlist's ID.
//   - read: the client call that reads id and its songs.
//
// Returns:
//   - []catalog.Track: the playable songs as tracks.
//   - error: the call failure.
func songTracks[T any](
	ctx context.Context, srv *server, id string, read func(ctx context.Context, id string) (T, []api.Song, error),
) ([]catalog.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, songs, err := read(ctx, id)
	if err != nil {
		return nil, err
	}

	return catalog.Playable(songs, srv.track), nil
}
