// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Stream is an open media stream.
type Stream struct {
	// Body is the encoded audio. It implements io.Seeker when the stream can seek.
	Body io.ReadCloser
	// Redial connects to a live stream again after its connection ends, retrying until it gives
	// up, such as an internet radio station's. Nil for a stream that ends with its connection.
	Redial func(ctx context.Context) (*Stream, error)
	// Name is a file name whose extension identifies the codec.
	Name string
	// Start is where Body starts in the track, for a stream [Seeker.OpenAt] opened partway
	// through, or 0.
	Start time.Duration
	// Length is the whole track's length, for a stream that starts partway through it, or 0 when
	// the stream does not say.
	Length time.Duration
}

// Source opens items by reference.
type Source interface {
	// Open returns the stream for ref. The caller closes it.
	Open(ctx context.Context, ref string) (*Stream, error)
}

// FFmpegUser is a source whose streams depend on whether ffmpeg is installed, such as a server
// that sends the formats only ffmpeg decodes as they are, and transcodes them otherwise. The
// registry tells it as it registers, and again whenever ffmpeg is set.
type FFmpegUser interface {
	// UseFFmpeg says whether ffmpeg decodes the formats gofi has no native decoder for.
	UseFFmpeg(found bool)
}

// Registry maps source names to sources and opens queue items for playback. It is safe for
// concurrent use, so a server the user adds while gofi runs registers beside the controller's
// opens.
type Registry struct {
	// sources holds the sources by name.
	sources map[string]Source
	// ffmpeg decodes the formats gofi has no native decoder for, or nil.
	ffmpeg *audio.FFmpeg
	// mu guards sources and ffmpeg.
	mu sync.RWMutex
}

// wholeReader fills each read completely until the stream ends.
type wholeReader struct {
	io.ReadCloser
}

// ErrUnknownSource is returned for an item whose source is not registered.
var ErrUnknownSource = errors.New("unknown source")

// ErrSignIn is matched by every failure that signing in to a source again fixes, such as
// credentials missing from the secrets store, credentials the service refuses, or a sign-in the
// service revoked. Sources wrap such failures with it, so callers tell them apart with
// [errors.Is] whatever the source's kind.
var ErrSignIn = errors.New("sign in again")

var _ playback.Opener = (*Registry)(nil)

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{sources: make(map[string]Source), ffmpeg: nil, mu: sync.RWMutex{}}
}

// Open opens item through its source and decodes it. A live stream, such as an internet radio
// station's, redials when its connection ends and plays silence meanwhile.
func (r *Registry) Open(ctx context.Context, item *playback.Item) (*audio.Decoded, error) {
	src, ff, err := r.lookup(item.Source)
	if err != nil {
		return nil, err
	}

	stream, err := src.Open(ctx, item.Ref)
	if err != nil {
		return nil, fmt.Errorf("%s source: %w", item.Source, err)
	}

	decoded, err := decode(ctx, stream, ff, item.Format.SampleRate)
	if err != nil {
		return nil, err
	}

	if stream.Redial == nil {
		return decoded, nil
	}

	// A live stream outlasts its connections: it redials when one ends.
	feed := audio.Feed{Decoded: decoded, Stop: stream.Body}

	return audio.NewLive(ctx, feed, &redialer{redial: stream.Redial, ff: ff}), nil
}

// Register adds src under name, replacing any source with the same name. A source that is an
// [FFmpegUser] learns whether ffmpeg is installed.
func (r *Registry) Register(name string, src Source) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.sources[name] = src

	if user, ok := src.(FFmpegUser); ok {
		user.UseFFmpeg(r.ffmpeg != nil)
	}
}

// UseFFmpeg decodes the formats gofi has no native decoder for, such as AAC and Opus, through
// ffmpeg. Without it, those items fail with [audio.ErrNeedsFFmpeg].
func (r *Registry) UseFFmpeg(ff *audio.FFmpeg) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.ffmpeg = ff

	for _, src := range r.sources {
		if user, ok := src.(FFmpegUser); ok {
			user.UseFFmpeg(ff != nil)
		}
	}
}

// lookup returns the source named name and the ffmpeg decoder.
//
// Parameters:
//   - name: the source name.
//
// Returns:
//   - Source: the source.
//   - *audio.FFmpeg: the ffmpeg decoder, or nil.
//   - error: [ErrUnknownSource].
//
//nolint:ireturn // Sources register as the interface.
func (r *Registry) lookup(name string) (Source, *audio.FFmpeg, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	src, ok := r.sources[name]
	if !ok {
		return nil, nil, fmt.Errorf("%w: %q", ErrUnknownSource, name)
	}

	return src, r.ffmpeg, nil
}

// decode decodes a stream by the codec its name gives.
//
// Parameters:
//   - ctx: bounds an ffmpeg decode for as long as it plays.
//   - stream: the stream, whose body the decoder takes over.
//   - ff: the ffmpeg decoder, or nil.
//   - rate: the stream's sample rate when its item says, which ffmpeg decodes a stream at when
//     the output follows the tracks' rates, or 0.
//
// Returns:
//   - *audio.Decoded: the decoder.
//   - error: the decode failure.
func decode(ctx context.Context, stream *Stream, ff *audio.FFmpeg, rate int) (*audio.Decoded, error) {
	codec := codecs.ForName(stream.Name)
	body := stream.Body

	// An Ogg name says only that the stream is Ogg, so its first page names the codec.
	if codec == media.CodecOgg {
		var err error

		body, codec, err = oggCodec(body)
		if err != nil {
			_ = stream.Body.Close()

			return nil, fmt.Errorf("decode: %w", err)
		}
	}

	// The WAV decoder reads frames with one Read and drops a frame cut short, so a stream that
	// reads ahead, and returns what it holds, is read in whole frames. A file reads whole already.
	if _, seeks := body.(io.Seeker); codec == media.CodecWAV && !seeks {
		body = wholeReader{ReadCloser: body}
	}

	var (
		decoded *audio.Decoded
		err     error
	)

	if codec != media.CodecUnknown && !audio.Native(codec) && ff != nil {
		decoded, err = ff.Decode(ctx, body, rate)
	} else {
		decoded, err = audio.Decode(ctx, body, codec)
	}

	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	return decoded, nil
}

// Read fills dst completely, unless the stream ends first.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a bare [io.EOF] at the end, or the stream's failure.
func (w wholeReader) Read(dst []byte) (int, error) {
	read, err := io.ReadFull(w.ReadCloser, dst)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		// The last bytes come now, and the next read reports the end.
		return read, nil
	}

	return read, err //nolint:wrapcheck // io.EOF must stay bare.
}
