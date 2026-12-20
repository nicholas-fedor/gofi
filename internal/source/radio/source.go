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
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Source plays stations by their stream URL. Each stream is read ahead on its own goroutine,
// which also strips the ICY metadata and sets the stream's titles in its [audio.LiveFeed]. A
// station whose response is an HLS playlist plays its segments in order, read ahead the same
// way. What a station says about its stream in its response headers, or its playlist, is the
// feed's Info. A station whose connection drops is redialed with backoff while it plays
// silence, and its titles go on into the same feed.
type Source struct {
	// http sends the requests.
	http *http.Client
	// links remembers which station's stream sent each art link, for [Source.Art].
	links *artLinks
	// backoff paces the redials of a dropped station.
	backoff backoff
}

// connection is one connection to a station.
type connection struct {
	// stream is the connection's audio.
	stream *audio.Stream
	// ahead reads the audio ahead.
	ahead *readahead.Reader
	// info is what the station says about its stream.
	info audio.Live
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
	// errBadURL is returned for a station URL that is not http or https, or that holds a user
	// name or password.
	errBadURL = errors.New("station URL must start with http:// or https:// and hold no user name or password")
	// errUnknownFormat is returned for a station whose format gofi cannot decode.
	errUnknownFormat = errors.New("unsupported station format")
	// errStation is returned when the station refuses the stream.
	errStation = errors.New("the station refused the stream")
	// errNoAnswer is returned for a station that does not answer within 15 seconds.
	errNoAnswer = errors.New("the station did not answer")
)

var (
	_ source.Source     = (*Source)(nil)
	_ source.ArtFetcher = (*Source)(nil)
)

// NewSource returns a source that plays stations. Its requests send no Referer when a station
// redirects, since a station's address can contain a listener key.
//
// Parameters:
//   - client: the HTTP client, such as one from [httpx.NewClient].
//
// Returns:
//   - *Source: the source.
func NewSource(client *http.Client) *Source {
	return &Source{
		http:  httpx.NoReferer(client),
		links: &artLinks{station: map[string]string{}, order: nil, mu: sync.Mutex{}},
		backoff: backoff{
			first: redialFirst, limit: redialLimit, giveUp: redialGiveUp, stall: redialStall, headers: answerHeaders,
		},
	}
}

// Open starts a station's stream and asks for ICY metadata, or follows its HLS playlist. It waits
// for its first audio. The stream redials when its connection drops. Its feed has what the
// station said about its stream, and the titles the station sends as it plays.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the station's stream URL.
//
// Returns:
//   - *audio.Stream: the audio, read ahead, with its codec and its live feed.
//   - error: the failure to start the stream, with a request failure redacted. Open fails for a
//     station URL that is not http or https, or that holds a user name or password. It fails when
//     the station refuses the stream or sends a format gofi cannot decode. It fails when the
//     station does not answer within 15 seconds or sends no audio. An HLS station also fails with
//     the HLS reader's refusal, such as [playlist.ErrEncrypted].
func (s *Source) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	feed := new(audio.LiveFeed)

	conn, err := s.answer(ctx, ref, feed)
	if err != nil {
		return nil, err
	}

	// The readers set only the feed's titles, so the info is set here, before the stream goes out.
	feed.Info = conn.info

	return conn.stream, nil
}

// connect asks a station for its stream and starts reading it ahead. A parser of the
// connection's own strips its ICY metadata, starting at the connection's first metadata interval.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the station's stream URL.
//   - feed: receives the titles, the station's feed across its redials.
//
// Returns:
//   - *connection: the connection, whose audio redials when the connection drops.
//   - error: a failure for a station URL that is not http or https, or that holds a user name or
//     password. A station that refuses the stream or sends a format gofi cannot decode fails too.
//     Otherwise, the redacted request failure.
func (s *Source) connect(ctx context.Context, ref string, feed *audio.LiveFeed) (*connection, error) {
	resp, err := s.request(ctx, ref)
	if err != nil {
		return nil, err
	}

	if playlistResponse(resp) {
		return s.connectHLS(ctx, ref, resp, feed)
	}

	codec := audio.CodecForMIME(resp.Header.Get("Content-Type"))
	if codec == audio.CodecUnknown {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %q", errUnknownFormat, resp.Header.Get("Content-Type"))
	}

	// A missing or bad icy-metaint means the station sends no metadata.
	metaint, err := strconv.Atoi(resp.Header.Get("Icy-Metaint"))
	if err != nil || metaint < 0 {
		metaint = 0
	}

	// A station that keeps the connection open but stops sending is ended, so it redials.
	guarded := readahead.NewStallGuard(resp.Body, readahead.StreamIdle)

	icy := newICYReader(guarded, metaint, func(now audio.OnAir) {
		s.links.name(now.Art, ref)
		feed.Set(now)
	})

	ahead := readahead.New(stream{Reader: icy, Closer: guarded}, 0)
	opened := &audio.Stream{
		Body: ahead, Codec: codec, Path: "", Start: 0, Length: 0,
		Redial: func(ctx context.Context) (*audio.Stream, error) { return s.redial(ctx, ref, feed) }, Live: feed,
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
//   - error: a failure for a station URL that is not http or https, or that holds a user name or
//     password. A station that refuses the stream fails too. Otherwise, the redacted request
//     failure.
func (s *Source) request(ctx context.Context, ref string) (*http.Response, error) {
	target, err := url.Parse(ref)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" || target.User != nil {
		return nil, errBadURL
	}

	// A station listed by a public directory may not lead gofi onto the user's own network.
	reqCtx, cancel := context.WithCancel(httpx.WithOrigin(ctx, ref))

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, ref, http.NoBody)
	if err != nil {
		cancel()

		return nil, fmt.Errorf("open station: %w", httpx.Redact(err))
	}

	req.Header.Set("Icy-Metadata", "1")
	req.Header.Set("User-Agent", build.UserAgent())

	resp, err := s.sendWithin(ctx, req, cancel)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %w", errStation, cause.Status(resp.StatusCode))
	}

	return resp, nil
}

// sendWithin sends a station request and ends it unless the station answers within the source's
// wait for headers, 15 seconds. A request answered in time is still open when the call returns,
// since the caller reads its body. Closing the body ends it.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - req: the request, made with a context that cancel ends.
//   - cancel: ends the request's context.
//
// Returns:
//   - *[http.Response]: the response, whose body ends the request as it closes.
//   - error: a failure for a station that does not answer within 15 seconds, or the redacted
//     request failure.
func (s *Source) sendWithin(ctx context.Context, req *http.Request, cancel context.CancelFunc) (*http.Response, error) {
	late := time.AfterFunc(s.backoff.headers, cancel)

	resp, err := s.http.Do(req)

	if !late.Stop() && ctx.Err() == nil {
		if err == nil {
			_ = resp.Body.Close()
		}

		cancel()

		return nil, fmt.Errorf("%w within %s", errNoAnswer, s.backoff.headers)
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
