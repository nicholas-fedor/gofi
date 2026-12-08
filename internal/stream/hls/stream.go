// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// Options configures a [Stream].
type Options struct {
	// Title receives the title of what plays as each segment that has one starts to be read.
	// The title comes from the segment's ID3 tag or its EXTINF tag, once per change. It runs on
	// the goroutine that reads the stream, so it must not block. The text comes from the server
	// as it is, so it must be cleaned before it is shown. Nil drops the titles.
	Title func(title string)
	// UserAgent is sent with every request, or "" to send Go's default.
	UserAgent string
	// Start is where reading starts in a playlist that ends, such as a track that seeks. Reading
	// starts at the segment that holds it, whose start [Stream.Start] reports. A live playlist
	// starts at its live edge whatever Start says.
	Start time.Duration
	// Fragmented reads a playlist that ends whose segments are fragmented MP4, for ffmpeg to
	// decode.
	//
	// The initialization section its EXT-X-MAP tag names goes first. Without it, such a stream is
	// refused.
	Fragmented bool
}

// Stream reads the segments of an HLS stream one after another, as one stream of bytes. A live
// stream reloads its playlist as it runs out of segments. A stream whose playlist ends reads to
// its last segment and then reports [io.EOF].
//
// Read runs every request, so it waits on the network. Call it from a goroutine that may wait,
// such as a read-ahead's, never from the audio thread. Close may be called from another
// goroutine, and ends a Read that waits.
type Stream struct {
	// loaded is when the playlist last began to load.
	loaded time.Time
	// grew is when the playlist last gained segments.
	grew time.Time
	// ctx bounds every request for as long as the stream plays.
	ctx context.Context //nolint:containedctx // The stream's requests run inside Read, which takes no context.
	// cancel ends ctx, for Close.
	cancel context.CancelFunc
	// client sends the requests.
	client *http.Client
	// playlist is the address of the media playlist, which a live stream reloads.
	playlist *url.URL
	// current is the segment being read, or nil between segments.
	current *segmentBody
	// codec labels the stream's codec, such as AAC, or "" when unknown.
	codec string
	// title is the last title reported.
	title string
	// init is the initialization section of fragmented MP4 segments, which the first segment
	// read is sent after, or nil.
	init []byte
	// pending are the segments queued and not yet read, oldest first.
	pending []playlist.Segment
	// opts holds the title callback, the User-Agent and how the stream starts.
	opts Options
	// next is the media sequence number of the segment after the last one queued.
	next int64
	// target is the playlist's target duration.
	target time.Duration
	// wait is how long after loaded the playlist may load again.
	wait time.Duration
	// begins is where the first segment read starts in the playlist.
	begins time.Duration
	// length is how long a playlist that ends lasts, or 0 for a live one.
	length time.Duration
	// bandwidth is the variant's peak bitrate in bits per second, or 0 when unknown.
	bandwidth int64
	// kind is the format of the segments, which the first segment tells.
	kind container
	// mu guards current and closed, which Close changes from another goroutine.
	mu sync.Mutex
	// finished reports that the stream read the last segment of a playlist that ends.
	finished atomic.Bool
	// ended reports that the playlist has an EXT-X-ENDLIST tag.
	ended bool
	// closed reports that Close was called.
	closed bool
}

// Reading a stream.
const (
	// maxPlaylist is the most bytes of a playlist read, about a day of 6-second segments.
	maxPlaylist = 2 << 20
	// maxInit is the most bytes read of the initialization section of fragmented MP4, many times
	// the size of an audio track's.
	maxInit = 1 << 20
	// playlistTimeout bounds loading one playlist.
	playlistTimeout = 15 * time.Second
	// segmentFloor is the least time a segment may take to arrive.
	segmentFloor = 30 * time.Second
	// segmentTargets is how many target durations a segment may take to arrive, when that is
	// longer than 30 seconds.
	segmentTargets = 4
	// segmentCeiling is the most time a segment may take to arrive, whatever target duration the
	// playlist claims. Real streams' segments last seconds, and a playlist may claim a day.
	segmentCeiling = 2 * time.Minute
	// edgeTargets is how many target durations from the end of a live playlist reading starts,
	// as RFC 8216 section 6.3.3 asks.
	edgeTargets = 3
	// staleTargets is how many target durations a live playlist may go without a new segment
	// before the stream gives up on it.
	staleTargets = 4
	// halfTarget divides the target duration for the wait after a reload that found nothing
	// new, as RFC 8216 section 6.3.4 asks.
	halfTarget = 2
)

var (
	// errRefused is returned when the server refuses a playlist or a segment.
	errRefused = errors.New("the server refused the stream")
	// errStale is returned once a live playlist stops gaining segments.
	errStale = errors.New("the live playlist stopped growing")
	// errClosed is returned by Read after Close.
	errClosed = errors.New("hls stream closed")
)

var _ io.ReadCloser = (*Stream)(nil)

// Bandwidth returns the peak bitrate of the variant playing.
//
// Returns:
//   - int64: the bitrate in bits per second, or 0 when the playlist does not say.
func (s *Stream) Bandwidth() int64 {
	return s.bandwidth
}

// Close ends the stream: it cancels any request in flight, including one a Read waits on, and
// closes the segment being read.
//
// Returns:
//   - error: always nil.
func (s *Stream) Close() error {
	s.cancel()

	s.mu.Lock()

	current := s.current

	s.current, s.closed = nil, true
	s.mu.Unlock()

	if current != nil {
		current.release()
	}

	return nil
}

// Codec labels the stream's codec for display, from the variant's codecs or else the segments'
// format.
//
// Returns:
//   - string: the label, such as AAC or MP3, or "" when unknown.
func (s *Stream) Codec() string {
	return s.codec
}

// Encoding returns the format the stream's bytes arrive in:
//   - MP3 for packed MP3, which gofi decodes itself.
//   - M4A for fragmented MP4.
//   - AAC for AAC and MPEG-TS, which ffmpeg decodes.
//
// Returns:
//   - audio.Codec: the codec.
func (s *Stream) Encoding() audio.Codec {
	switch s.kind {
	case containerMP3:
		return audio.CodecMP3
	case containerMP4:
		return audio.CodecM4A
	case containerTS, containerADTS:
		return audio.CodecAAC
	default:
		return audio.CodecAAC
	}
}

// Ended reports whether the stream read the last segment of a playlist that ends, such as a
// finished event. It is false for a stream that lost its connection.
//
// Returns:
//   - bool: whether the stream ended with its playlist.
func (s *Stream) Ended() bool {
	return s.finished.Load()
}

// Length returns how long a playlist that ends lasts, by its segments' EXTINF tags.
//
// Returns:
//   - [time.Duration]: the length, or 0 for a live playlist.
func (s *Stream) Length() time.Duration {
	return s.length
}

// Read returns the next bytes of the stream, loading segments and reloading the playlist as it
// needs.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a bare [io.EOF] after the last segment of a playlist that ends, the failure of a live
//     playlist that stopped growing, the server's refusal, an error after Close, or the redacted
//     request failure.
func (s *Stream) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}

	for {
		current, err := s.segmentBody()
		if err != nil {
			return 0, err
		}

		read, err := current.reader.Read(dst)

		switch {
		case errors.Is(err, io.EOF):
			s.closeCurrent()

			if read > 0 {
				return read, nil
			}
		case err != nil:
			s.closeCurrent()

			return read, s.failure("read segment", err)
		default:
			return read, nil
		}
	}
}

// Start returns where the stream starts in its playlist: the start of the segment that contains
// [Options.Start], or 0.
//
// Returns:
//   - [time.Duration]: the start.
func (s *Stream) Start() time.Duration {
	return s.begins
}

// closeCurrent closes the segment being read, unless Close already did.
func (s *Stream) closeCurrent() {
	s.mu.Lock()

	current := s.current

	s.current = nil
	s.mu.Unlock()

	if current != nil {
		current.release()
	}
}

// failure wraps a failure of the stream's requests. After Close, it is the closed-stream failure
// instead.
//
// Parameters:
//   - action: what the stream was doing.
//   - err: the failure.
//
// Returns:
//   - error: the wrapped failure.
func (s *Stream) failure(action string, err error) error {
	if s.ctx.Err() != nil {
		return errClosed
	}

	return fmt.Errorf("%s: %w", action, httpx.Redact(err))
}

// report passes a segment's title on when it differs from the last one.
//
// Parameters:
//   - title: the title, or "".
func (s *Stream) report(title string) {
	if title == "" || title == s.title || s.opts.Title == nil {
		return
	}

	s.title = title
	s.opts.Title(title)
}

// segmentBody returns the segment being read, opening the next one when none is.
//
// Returns:
//   - *segmentBody: the segment.
//   - error: the closed-stream failure after Close, a bare [io.EOF] after the last segment, or
//     the failure to open the next one.
func (s *Stream) segmentBody() (*segmentBody, error) {
	s.mu.Lock()

	current, closed := s.current, s.closed
	s.mu.Unlock()

	switch {
	case closed:
		return nil, errClosed
	case current != nil:
		return current, nil
	default:
	}

	opened, err := s.openNext()
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		opened.release()

		return nil, errClosed
	}

	s.current = opened

	return opened, nil
}
