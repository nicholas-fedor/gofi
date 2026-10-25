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
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Source plays stations by their stream URL. Each stream is read ahead on its own goroutine,
// which also strips the ICY metadata and reports titles. A station that answers with an HLS
// playlist plays its segments in order, read ahead the same way. What a station says about its
// stream in its response headers, or its playlist, is reported as the stream opens. A station
// whose connection drops is redialed with backoff while it plays silence, and the title and
// details it reported stay.
type Source struct {
	// http sends the requests.
	http *http.Client
	// titles receives what each station says is on air.
	titles *Titles
	// streams receives what each station says about its stream, or nil to drop it.
	streams *Streams
	// backoff paces the redials of a dropped station.
	backoff backoff
}

// connection is one connection to a station.
type connection struct {
	// stream is the connection's audio.
	stream *sources.Stream
	// ahead reads the audio ahead.
	ahead *readahead.Reader
	// info is what the station says about its stream.
	info media.Live
}

// stream is a station's audio with its metadata stripped, closed through the response body.
type stream struct {
	io.Reader
	io.Closer
}

// answeredBody is a station's response body, which ends the request's context as it closes.
type answeredBody struct {
	io.ReadCloser

	// cancel ends the request's context.
	cancel context.CancelFunc
}

var (
	// ErrBadURL is returned for a station URL that is not http or https, or that holds a user
	// name or password.
	ErrBadURL = errors.New("station URL must start with http:// or https:// and hold no user name or password")
	// ErrUnknownFormat is returned for a station whose format gofi cannot decode.
	ErrUnknownFormat = errors.New("unsupported station format")
	// ErrStation is returned when the station refuses the stream.
	ErrStation = errors.New("the station refused the stream")
	// ErrNoAnswer is returned for a station that does not answer within [answerHeaders].
	ErrNoAnswer = errors.New("the station did not answer")
)

var _ sources.Source = (*Source)(nil)

// NewSource returns a source that plays stations and reports their titles to titles. Its
// requests send no Referer when a station redirects, since a station's address can carry a
// listener key.
//
// Parameters:
//   - client: the HTTP client, usually [httpx.NewClient].
//   - titles: receives titles, or nil to drop them.
//
// Returns:
//   - *Source: the source.
func NewSource(client *http.Client, titles *Titles) *Source {
	return &Source{
		http: httpx.NoReferer(client), titles: titles, streams: nil,
		backoff: backoff{
			first: redialFirst, limit: redialLimit, giveUp: redialGiveUp, stall: redialStall, headers: answerHeaders,
		},
	}
}

// Open starts a station's stream, asking for ICY metadata, or follows its HLS playlist, and waits
// for its first audio. The stream redials when its connection drops.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the station's stream URL.
//
// Returns:
//   - *sources.Stream: the audio, read ahead, named so its extension gives the codec.
//   - error: [ErrBadURL], [ErrStation], [ErrUnknownFormat], [ErrNoAnswer], errSilent for a
//     station that sends no audio, the HLS reader's refusal, such as [hls.ErrEncrypted], or the
//     redacted request failure.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	conn, err := s.answer(ctx, ref)
	if err != nil {
		return nil, err
	}

	// Open runs on the playback controller's goroutine, so the report must not wait.
	if s.streams != nil {
		s.streams.Set(ref, conn.info)
	}

	return conn.stream, nil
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

// connect asks a station for its stream and starts reading it ahead, with its ICY metadata
// stripped by a parser of its own, which starts at the connection's first metadata interval.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the station's stream URL.
//
// Returns:
//   - *connection: the connection, whose audio redials when the connection drops.
//   - error: [ErrBadURL], [ErrStation], [ErrUnknownFormat], or the redacted request failure.
func (s *Source) connect(ctx context.Context, ref string) (*connection, error) {
	resp, err := s.request(ctx, ref)
	if err != nil {
		return nil, err
	}

	if playlistResponse(resp) {
		return s.connectHLS(ctx, ref, resp)
	}

	codec := codecs.ForMIME(resp.Header.Get("Content-Type"))
	if codec == media.CodecUnknown {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, resp.Header.Get("Content-Type"))
	}

	// A missing or bad icy-metaint means the station sends no metadata.
	metaint, err := strconv.Atoi(resp.Header.Get("Icy-Metaint"))
	if err != nil || metaint < 0 {
		metaint = 0
	}

	// A station that keeps the connection open but stops sending is ended, so it redials.
	guarded := readahead.NewStallGuard(resp.Body, readahead.StreamIdle)

	audio := newICYReader(guarded, metaint, func(title string) {
		if s.titles != nil {
			s.titles.Set(ref, title)
		}
	})

	name := "station" + codecs.Extension(codec)
	ahead := readahead.New(stream{Reader: audio, Closer: guarded}, 0)
	opened := &sources.Stream{
		Body: ahead, Name: name, Start: 0, Length: 0,
		Redial: func(ctx context.Context) (*sources.Stream, error) { return s.redial(ctx, ref) },
	}

	return &connection{stream: opened, ahead: ahead, info: streamInfo(resp.Header, codec, metaint)}, nil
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
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" || target.User != nil {
		return nil, ErrBadURL
	}

	// A station listed by a public directory may not lead gofi onto the user's own network.
	reqCtx, cancel := context.WithCancel(httpx.WithOrigin(ctx, ref))

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, ref, http.NoBody)
	if err != nil {
		cancel()

		return nil, fmt.Errorf("open station: %w", httpx.Redact(err))
	}

	req.Header.Set("Icy-Metadata", "1")
	req.Header.Set("User-Agent", userAgent)

	resp, err := s.sendWithin(ctx, req, cancel)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: HTTP %d", ErrStation, resp.StatusCode)
	}

	return resp, nil
}

// sendWithin sends a station request and ends it unless the station answers within
// [backoff.headers]. The body outlives the call, so only a late answer ends the request, and
// closing the body ends it afterwards.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - req: the request, made with a context that cancel ends.
//   - cancel: ends the request's context.
//
// Returns:
//   - *[http.Response]: the response, whose body ends the request as it closes.
//   - error: [ErrNoAnswer], or the redacted request failure.
func (s *Source) sendWithin(ctx context.Context, req *http.Request, cancel context.CancelFunc) (*http.Response, error) {
	late := time.AfterFunc(s.backoff.headers, cancel)

	resp, err := s.http.Do(req)

	if !late.Stop() && ctx.Err() == nil {
		if err == nil {
			_ = resp.Body.Close()
		}

		cancel()

		return nil, fmt.Errorf("%w within %s", ErrNoAnswer, s.backoff.headers)
	}

	if err != nil {
		cancel()

		return nil, fmt.Errorf("open station: %w", httpx.Redact(err))
	}

	resp.Body = answeredBody{ReadCloser: resp.Body, cancel: cancel}

	return resp, nil
}

// Close closes the body, then ends the request's context.
//
// Returns:
//   - error: the body's close failure.
func (b answeredBody) Close() error {
	err := b.ReadCloser.Close()

	b.cancel()

	return err //nolint:wrapcheck // The body's close failure passes through as it is.
}
