// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// Stream is an open media stream.
type Stream struct {
	// Body is the encoded audio. It implements io.Seeker when the stream can seek.
	Body io.ReadCloser
	// Redial connects to a live stream again after its connection ends, such as an internet radio
	// station's. It retries until it gives up. It is nil for a stream that ends with its connection.
	// The stream it returns has a Redial of its own, which applies once that connection ends.
	Redial func(ctx context.Context) (*Stream, error)
	// Live carries what a live stream says about itself and has on air, or nil for a stream that
	// says nothing. It is the same feed across the stream's redials.
	Live *LiveFeed
	// Path is the local file Body reads, or "" for a stream from anywhere else. A decoder that
	// reads a file by its path uses it.
	Path string
	// Codec is the format the body's bytes arrive in, which says how to decode them.
	Codec Codec
	// Start is where Body starts in the track for a stream a source opened partway through, or
	// 0.
	Start time.Duration
	// Length is the whole track's length for a stream that starts partway through it, or 0 when
	// the stream does not say.
	Length time.Duration
}

// LiveFeed carries what a live stream says about itself and what it has on air, from the readers
// of its connections to the player. A stream keeps one feed across its redials. Set never blocks,
// which lets a reader call it from its read-ahead goroutine. The player takes the latest when it
// looks.
type LiveFeed struct {
	// onAir is what the stream said last it has on air.
	onAir OnAir
	// Info is what the stream said about itself as it opened. The source sets it before it hands
	// the stream over, and it stays as it is after.
	Info Live
	// mu guards onAir and fresh.
	mu sync.Mutex
	// fresh reports whether onAir came since the player last took it.
	fresh bool
}

// OnAir is what a live stream says it has on air now.
type OnAir struct {
	// Title is the title, such as Artist - Title, or "".
	Title string
	// Art is the http or https link to the art the stream names with it, such as the album's
	// cover or the station's logo, or "".
	Art string
}

// Format describes how a track's file is encoded as its source reports it, for display. A
// source may transcode the file for playback, so the audio heard can differ. Each field is its
// zero value when unknown.
type Format struct {
	// Codec is the codec's name in upper case, such as FLAC or MP3. When the source gives no
	// codec, it is the file format's name, such as M4A.
	Codec string
	// BitDepth is the number of bits per sample, such as 16.
	BitDepth int
	// SampleRate is the number of samples per second, such as 44100.
	SampleRate int
	// Bitrate is the number of kilobits per second, such as 320. For a variable bitrate it is
	// the average or nominal rate the source gives.
	Bitrate int
}

// Live is what a live stream says about itself when it opens, such as an internet radio
// station's. Each field is its zero value when the stream does not say.
type Live struct {
	// Name is the stream's own name, such as SomaFM: Groove Salad.
	Name string
	// Genre is the stream's genre, such as Ambient.
	Genre string
	// Description is the stream's description, such as Ambient beats & grooves.
	Description string
	// Format is how the stream is encoded. A stream reports its codec and bitrate.
	Format Format
	// Variable reports whether the bitrate follows the music, as a lossless stream's does.
	// Format.Bitrate is then only approximate.
	Variable bool
	// ICY reports whether the stream sends ICY metadata, which gives the titles of what is on
	// air.
	ICY bool
}

// ErrNotSeekable is returned for a stream that cannot seek. A seek of a live stream returns it,
// and so does a source that cannot open a track partway through.
var ErrNotSeekable = errors.New("track is not seekable")

// Set records what the stream has on air now, in place of what the player has not taken.
//
// Parameters:
//   - now: what is on air.
func (f *LiveFeed) Set(now OnAir) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.onAir, f.fresh = now, true
}

// Take takes what the stream set on air since the last call.
//
// Returns:
//   - OnAir: the latest on air.
//   - bool: whether it came since the last call.
func (f *LiveFeed) Take() (OnAir, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	fresh := f.fresh

	f.fresh = false

	return f.onAir, fresh
}
