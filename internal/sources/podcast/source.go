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
	"path"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/splice"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Source plays podcast episodes by their IDs, which are the refs of their queue items, and
// lists and searches the podcasts in the database.
type Source struct {
	// db is the database the podcasts are in.
	db *store.Store
	// http fetches the episodes' audio and cover art.
	http *http.Client
}

// enclosure is an episode's audio file, read by byte ranges.
type enclosure struct {
	// client sends the requests.
	client *http.Client
	// address is the file's address.
	address string
}

// Name names the podcast source in queue items.
const Name = podcasts.SourceName

// userAgent names gofi to podcast hosts.
const userAgent = "gofi"

var (
	// ErrUnknownFormat is returned for an episode whose audio format gofi cannot tell.
	ErrUnknownFormat = errors.New("unsupported episode format")
	// ErrRefused is returned when the host refuses an episode's audio.
	ErrRefused = errors.New("the host refused the episode")
)

var (
	_ sources.Source = (*Source)(nil)
	_ sources.Seeker = (*Source)(nil)
	_ splice.Fetcher = enclosure{client: nil, address: ""}
)

// NewSource returns a source of the podcasts in db.
//
// Parameters:
//   - db: the database.
//   - client: the HTTP client, usually [httpx.NewClient].
//
// Returns:
//   - *Source: the source.
func NewSource(db *store.Store, client *http.Client) *Source {
	return &Source{db: db, http: client}
}

// Open streams an episode's audio from its start, read ahead on its own goroutine, so the
// decoder waits on memory instead of on the host.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the episode's ID.
//
// Returns:
//   - *sources.Stream: the audio, named so its extension gives the codec, with the episode's
//     length when the feed gives it.
//   - error: [podcasts.ErrBadRef], [podcasts.ErrNoEpisode], [ErrRefused], [ErrUnknownFormat], or
//     the redacted request failure.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	episode, err := s.episode(ctx, ref)
	if err != nil {
		return nil, err
	}

	resp, err := get(ctx, s.http, episode.EnclosureURL, nil)
	if err != nil {
		return nil, err
	}

	ext, ok := extension(resp.Header.Get("Content-Type"), &episode)
	if !ok {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, episode.EnclosureType)
	}

	return &sources.Stream{
		Body: httpx.NewReadAhead(resp.Body, 0), Redial: nil, Name: "episode" + ext, Start: 0,
		Length: episode.Duration,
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
//   - *sources.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [audio.ErrNotSeekable] for an episode that cannot start partway
//     through, or the lookup or request failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*sources.Stream, error) {
	episode, err := s.episode(ctx, ref)
	if err != nil {
		return nil, err
	}

	stream, err := splice.Open(ctx, enclosure{client: s.http, address: episode.EnclosureURL}, offset)

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(err, splice.ErrUnspliceable), errors.Is(err, httpx.ErrNoRanges):
		return nil, fmt.Errorf("%w: %w", audio.ErrNotSeekable, err)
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
	return get(ctx, e.client, e.address, http.Header{"Range": {httpx.RangeHeader(first, last)}})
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

// get sends a GET request to a podcast host.
//
// Parameters:
//   - ctx: bounds the request and the read of its body.
//   - client: sends the request.
//   - address: the address.
//   - header: headers to send, or nil.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, whose body the caller closes.
//   - error: [ErrRefused] for another status, or the redacted request failure.
func get(ctx context.Context, client *http.Client, address string, header http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("open episode: %w", httpx.Redact(err))
	}

	maps.Copy(req.Header, header)

	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("open episode: %w", httpx.Redact(err))
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: HTTP %d", ErrRefused, resp.StatusCode)
	}

	return resp, nil
}

// extension tells the codec of an episode's audio: by the media type the host sent, else the
// one the feed gave, else the file name's extension.
//
// Parameters:
//   - contentType: the Content-Type the host sent.
//   - episode: the episode.
//
// Returns:
//   - string: the extension with its dot, such as .mp3.
//   - bool: whether gofi decodes the format.
func extension(contentType string, episode *podcasts.Episode) (string, bool) {
	if ext, ok := httpx.AudioExtension(contentType); ok {
		return ext, true
	}

	if ext, ok := httpx.AudioExtension(episode.EnclosureType); ok {
		return ext, true
	}

	parsed, err := url.Parse(episode.EnclosureURL)
	if err != nil {
		return "", false
	}

	ext := path.Ext(parsed.Path)

	return ext, audio.CodecForName(ext) != audio.CodecUnknown
}
