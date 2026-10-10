// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Source plays stations by their stream URL. Each stream is read ahead on its own goroutine,
// which also strips the ICY metadata and reports titles. What a station says about its stream
// in its response headers is reported as the stream opens.
type Source struct {
	// http sends the requests.
	http *http.Client
	// titles receives what each station says is on air.
	titles *Titles
	// streams receives what each station says about its stream, or nil to drop it.
	streams *Streams
}

// stream is a station's audio with its metadata stripped, closed through the response body.
type stream struct {
	io.Reader
	io.Closer
}

// Name names radio as a source in queue items.
const Name = "radio"

var (
	// ErrBadURL is returned for a station URL that is not http or https.
	ErrBadURL = errors.New("station URL must start with http:// or https://")
	// ErrUnknownFormat is returned for a station whose format gofi cannot decode.
	ErrUnknownFormat = errors.New("unsupported station format")
	// ErrStation is returned when the station refuses the stream.
	ErrStation = errors.New("the station refused the stream")
)

var _ sources.Source = (*Source)(nil)

// NewSource returns a source that plays stations and reports their titles to titles.
//
// Parameters:
//   - client: the HTTP client, usually [httpx.NewClient].
//   - titles: receives titles, or nil to drop them.
//
// Returns:
//   - *Source: the source.
func NewSource(client *http.Client, titles *Titles) *Source {
	return &Source{http: client, titles: titles, streams: nil}
}

// Open starts a station's stream, asking for ICY metadata.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the station's stream URL.
//
// Returns:
//   - *sources.Stream: the audio, read ahead, named so its extension gives the codec.
//   - error: [ErrBadURL], [ErrStation], [ErrUnknownFormat], or the redacted request failure.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	resp, err := s.request(ctx, ref)
	if err != nil {
		return nil, err
	}

	ext, ok := httpx.AudioExtension(resp.Header.Get("Content-Type"))
	if !ok {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, resp.Header.Get("Content-Type"))
	}

	// A missing or bad icy-metaint means the station sends no metadata.
	metaint, err := strconv.Atoi(resp.Header.Get("Icy-Metaint"))
	if err != nil || metaint < 0 {
		metaint = 0
	}

	audio := newICYReader(resp.Body, metaint, func(title string) {
		if s.titles != nil {
			s.titles.Set(ref, title)
		}
	})

	body := httpx.NewReadAhead(stream{Reader: audio, Closer: resp.Body}, 0)
	name := "station" + ext

	// Open runs on the playback controller's goroutine, so the report must not wait.
	if s.streams != nil {
		s.streams.Set(ref, streamInfo(resp.Header, name, metaint))
	}

	return &sources.Stream{Body: body, Name: name}, nil
}

// UseStreams reports what each station says about its stream to streams as the stream opens:
// its name, genre, description, codec and bitrate, and whether it sends ICY metadata. Call it
// before playback starts, because Open reads the box on the controller's goroutine without a
// lock.
//
// Parameters:
//   - streams: receives the reports.
func (s *Source) UseStreams(streams *Streams) {
	s.streams = streams
}

// request asks a station for its stream with ICY metadata.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the station's stream URL.
//
// Returns:
//   - *[http.Response]: the response, with a 200 status, whose body the caller closes.
//   - error: [ErrBadURL], [ErrStation], or the redacted request failure.
func (s *Source) request(ctx context.Context, ref string) (*http.Response, error) {
	target, err := url.Parse(ref)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return nil, ErrBadURL
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ref, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("open station: %w", httpx.Redact(err))
	}

	req.Header.Set("Icy-Metadata", "1")
	req.Header.Set("User-Agent", "gofi")

	resp, err := s.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("open station: %w", httpx.Redact(err))
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: HTTP %d", ErrStation, resp.StatusCode)
	}

	return resp, nil
}
