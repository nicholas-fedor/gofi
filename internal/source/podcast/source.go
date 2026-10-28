// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/splice"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Locator finds the addresses of a podcast's cover art and of its episodes' audio, which the
// database keeps for a public feed, and which a private feed's library finds in the feed itself.
type Locator interface {
	// Enclosure returns the address of an episode's audio.
	Enclosure(ctx context.Context, episode *podcasts.Episode) (string, error)
	// Image returns the address of a podcast's cover art, or "" when it has none.
	Image(ctx context.Context, podcast *podcasts.Podcast) (string, error)
}

// Source plays podcast episodes by their IDs, which are the refs of their queue items, and
// lists and searches the podcasts in the database.
type Source struct {
	// db is the database the podcasts are in.
	db *store.Store
	// http fetches the public feeds' audio and cover art.
	http *http.Client
	// private fetches the private feeds' audio and cover art, passing their addresses to no
	// other server.
	private *http.Client
	// locate finds the addresses of the audio and the cover art.
	locate Locator
}

// enclosure is an episode's audio file, read by byte ranges.
type enclosure struct {
	// client sends the requests.
	client *http.Client
	// redact hides the address in a failure.
	redact func(err error) error
	// address is the file's address.
	address string
	// origin is the address of the feed that names the file, whose network the file's requests
	// keep to.
	origin string
}

// userAgent names gofi to podcast hosts.
const userAgent = "gofi"

var (
	// ErrUnknownFormat is returned for an episode whose audio format gofi cannot tell.
	ErrUnknownFormat = errors.New("unsupported episode format")
	// ErrRefused is returned when the host refuses an episode's audio.
	ErrRefused = errors.New("the host refused the episode")
)

var (
	_ source.Source  = (*Source)(nil)
	_ source.Seeker  = (*Source)(nil)
	_ splice.Fetcher = enclosure{client: nil, redact: nil, address: "", origin: ""}
	_ Locator        = (*podcasts.Library)(nil)
)

// NewSource returns a source of the podcasts in db.
//
// Parameters:
//   - db: the database.
//   - client: the HTTP client, usually [httpx.NewClient].
//   - locate: finds the addresses of the audio and the cover art, usually the
//     [podcasts.Library] of db.
//
// Returns:
//   - *Source: the source.
func NewSource(db *store.Store, client *http.Client, locate Locator) *Source {
	return &Source{db: db, http: client, private: httpx.Private(client), locate: locate}
}

// Open streams an episode's audio from its start, read ahead on its own goroutine, so the
// decoder waits on memory instead of on the host. A connection that drops or stalls asks for the
// rest of the file from the next byte, from a host that sends ranges.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the episode's ID.
//
// Returns:
//   - *media.Stream: the audio, named so its extension gives the codec, with the episode's
//     length when the feed gives it.
//   - error: [podcasts.ErrBadRef], [podcasts.ErrNoEpisode], [podcasts.ErrNotInFeed],
//     [ErrRefused], [ErrUnknownFormat], or the redacted request failure.
func (s *Source) Open(ctx context.Context, ref string) (*media.Stream, error) {
	episode, err := s.episode(ctx, ref)
	if err != nil {
		return nil, err
	}

	file, err := s.enclosureOf(ctx, &episode)
	if err != nil {
		return nil, err
	}

	resp, err := file.get(ctx, nil)
	if err != nil {
		return nil, err
	}

	codec := codecOf(resp.Header.Get("Content-Type"), &episode, file.address)
	if codec == media.CodecUnknown {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, episode.EnclosureType)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return file.Fetch(ctx, first, -1)
	}
	body := readahead.Open(ctx, resp.Body, readahead.Resume{Refetch: refetch, Start: 0}, readahead.LimitFor(codec))

	return &media.Stream{
		Body: body, Redial: nil, Live: nil, Codec: codec, Path: "", Start: 0, Length: episode.Duration,
	}, nil
}

// OpenAt opens an episode partway through, for a seek or a resume. An MP3, FLAC or WAV file is
// read from the byte where offset lies, by a range request, as a media server's songs are. Other
// formats, and hosts that do not send ranges, cannot start partway through.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the episode's ID.
//   - offset: where to start.
//
// Returns:
//   - *media.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [media.ErrNotSeekable] for an episode that cannot start partway
//     through, or the lookup or request failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error) {
	episode, err := s.episode(ctx, ref)
	if err != nil {
		return nil, err
	}

	file, err := s.enclosureOf(ctx, &episode)
	if err != nil {
		return nil, err
	}

	stream, err := splice.Open(ctx, file, offset)

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(err, splice.ErrUnspliceable), errors.Is(err, httpx.ErrNoRanges):
		return nil, fmt.Errorf("%w: %w", media.ErrNotSeekable, err)
	default:
		return nil, fmt.Errorf("open at %s: %w", offset, err)
	}
}

// Fetch reads a byte range of the episode's file.
//
// Parameters:
//   - ctx: bounds the read.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status.
//   - error: [ErrRefused], or the redacted request failure.
func (e enclosure) Fetch(ctx context.Context, first, last int64) (*http.Response, error) {
	return e.get(ctx, http.Header{"Range": {httpx.RangeHeader(first, last)}})
}

// enclosureOf returns the file of an episode's audio, at the address the locator finds. A
// private feed's episode, whose row keeps no address, is fetched by a client that passes the
// address to no other server, and a failure shows only the address's scheme and host, since its
// path can hold the feed's token.
//
// Parameters:
//   - ctx: bounds finding the address.
//   - episode: the episode.
//
// Returns:
//   - enclosure: the file.
//   - error: the locator's failure, such as [podcasts.ErrNotInFeed].
func (s *Source) enclosureOf(ctx context.Context, episode *podcasts.Episode) (enclosure, error) {
	address, err := s.locate.Enclosure(ctx, episode)
	if err != nil {
		return enclosure{}, fmt.Errorf("open episode: %w", err)
	}

	podcast, err := podcasts.Get(ctx, s.db, episode.PodcastID)
	if err != nil {
		return enclosure{}, fmt.Errorf("open episode: %w", err)
	}

	if episode.EnclosureURL == "" {
		return s.privateFile(address, podcast.FeedURL), nil
	}

	return enclosure{client: s.http, redact: httpx.Redact, address: address, origin: podcast.FeedURL}, nil
}

// episode looks up the episode a ref names.
//
// Parameters:
//   - ctx: bounds the query.
//   - ref: the episode's ID.
//
// Returns:
//   - podcasts.Episode: the episode.
//   - error: [podcasts.ErrBadRef], [podcasts.ErrNoEpisode], or the query failure.
func (s *Source) episode(ctx context.Context, ref string) (podcasts.Episode, error) {
	id, err := podcasts.ParseRef(ref)
	if err != nil {
		return podcasts.Episode{}, fmt.Errorf("open episode: %w", err)
	}

	episode, err := podcasts.EpisodeByID(ctx, s.db, id)
	if err != nil {
		return podcasts.Episode{}, fmt.Errorf("open episode: %w", err)
	}

	return episode, nil
}

// privateFile returns a file a private feed names, such as its audio or its cover art, fetched
// by a client that passes its address to no other server, whose failures show only the
// address's scheme and host.
//
// Parameters:
//   - address: the file's address.
//   - feed: the address of the feed that names it, as the database keeps it.
//
// Returns:
//   - enclosure: the file.
func (s *Source) privateFile(address, feed string) enclosure {
	origin := podcasts.OriginOf(address)

	return enclosure{
		client: s.private, redact: func(err error) error { return podcasts.HideURL(err, origin) }, address: address,
		origin: feed,
	}
}

// get sends a GET request for the file.
//
// Parameters:
//   - ctx: bounds the request and the read of its body.
//   - header: headers to send, or nil.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, whose body the caller closes.
//   - error: [ErrRefused] for another status, or the redacted request failure.
func (e enclosure) get(ctx context.Context, header http.Header) (*http.Response, error) {
	// A public feed may not lead gofi onto the user's own network.
	req, err := http.NewRequestWithContext(httpx.WithOrigin(ctx, e.origin), http.MethodGet, e.address, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("open episode: %w", e.redact(err))
	}

	maps.Copy(req.Header, header)

	req.Header.Set("User-Agent", userAgent)

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("open episode: %w", e.redact(err))
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: HTTP %d", ErrRefused, resp.StatusCode)
	}

	return resp, nil
}

// codecOf tells the codec of an episode's audio: by the media type the host sent, else the one
// the feed gave, else the file name's extension.
//
// Parameters:
//   - contentType: the Content-Type the host sent.
//   - episode: the episode.
//   - address: the audio's address.
//
// Returns:
//   - media.Codec: the codec, or [media.CodecUnknown] for a format gofi does not decode.
func codecOf(contentType string, episode *podcasts.Episode, address string) media.Codec {
	if codec := codecs.ForMIME(contentType); codec != media.CodecUnknown {
		return codec
	}

	if codec := codecs.ForMIME(episode.EnclosureType); codec != media.CodecUnknown {
		return codec
	}

	parsed, err := url.Parse(address)
	if err != nil {
		return media.CodecUnknown
	}

	return codecs.ForName(parsed.Path)
}
