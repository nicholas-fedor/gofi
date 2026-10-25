// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"errors"
	"time"
)

// FrameSource produces interleaved stereo frames for a [Sink].
//
// Stream is called from the sink's read goroutine. It must fill dst completely, using silence
// when there is nothing to play, must not block on the network, and must not call back into the
// sink.
type FrameSource interface {
	Stream(dst [][2]float64)
}

// Sink is the audio output device stream.
type Sink interface {
	// Play starts or resumes pulling frames from the source.
	Play()
	// Pause stops output immediately, keeping buffered frames for the next Play.
	Pause()
	// SetVolume sets the output gain, where 1 is unity. The device ramps to it smoothly.
	SetVolume(volume float64)
	// Flush discards buffered frames, then runs fn while no Stream call is in flight. A playing
	// sink keeps playing afterwards.
	Flush(fn func())
	// Buffered returns the number of frames pulled from the source but not yet sent to the
	// device.
	Buffered() int
	// SampleRate returns the output sample rate in frames per second.
	SampleRate() int
	// Err returns a fatal device or stream error, if any, which wraps [ErrDevice]. A sink that
	// reports an error is no longer usable.
	Err() error
}

// DeviceSink is a [Sink] that says what it plays through.
type DeviceSink interface {
	Sink

	// Device returns what the output plays through now.
	Device() Device
}

// Options configures [Open].
type Options struct {
	// AppName is shown by the OS audio mixer.
	AppName string
	// SampleRate is the output rate in frames per second. Zero means [DefaultSampleRate].
	SampleRate int
	// DeviceBuffer is the driver buffer length. Zero means the driver default.
	DeviceBuffer time.Duration
	// StreamBuffer is how much audio the sink reads ahead of the device. Zero means the backend
	// default.
	StreamBuffer time.Duration
}

// Device says what an output plays through, as far as gofi can tell. It holds no address or
// credential, so it is safe to show.
type Device struct {
	// Backend names the sound system the output plays through and its device, such as null, or
	// "" when the output cannot tell which one it uses.
	Backend string
	// Format names the sample format the output sends, such as float32.
	Format string
	// SampleRate is the output rate in frames per second.
	SampleRate int
}

// RateFollower is a [FrameSource] whose output rate follows what it plays, such as an [Engine]
// that plays each track at its own rate. A sink that can change its rate asks after each Stream
// call whether the source wants another rate. When it does, the sink plays out what it holds,
// opens the output at that rate, or at the nearest one it can, and says so with SetRate. The
// source streams silence until then.
type RateFollower interface {
	FrameSource

	// WantRate returns the rate the output must switch to before the source streams on, or 0.
	WantRate() int
	// SetRate tells the source the rate the output runs at now.
	SetRate(rate int)
}

const (
	// DefaultSampleRate is the output sample rate used when none is configured. Most music is
	// mastered at 44.1 kHz, so this avoids resampling in the common case.
	DefaultSampleRate = 44100
	// sampleFormat names the sample format every output sends: 32-bit float, little-endian.
	sampleFormat = "float32"
)

// The rates an output can follow.
const (
	// minFollowRate is the lowest rate a track plays at on its own.
	minFollowRate = 8000
	// maxFollowRate is the highest rate a track plays at on its own, the highest PulseAudio
	// takes.
	maxFollowRate = 384_000
)

// ErrDevice is wrapped by the error a sink's Err reports when the audio device fails, such as
// when it is unplugged or another program holds it.
var ErrDevice = errors.New("audio device failed")

// The output of every build says what it plays through.
var _ DeviceSink = (*Fixed)(nil)

// sampleRate returns the configured output rate, or the default.
func (o *Options) sampleRate() int {
	if o.SampleRate > 0 {
		return o.SampleRate
	}

	return DefaultSampleRate
}

// Playable reports whether a track at a rate plays at it on its own.
//
// Parameters:
//   - rate: the track's rate.
//
// Returns:
//   - bool: true from 8 kHz to 384 kHz.
func Playable(rate int) bool {
	return rate >= minFollowRate && rate <= maxFollowRate
}

// FrameTime returns how long frames last at a rate.
//
// Parameters:
//   - frames: how many frames.
//   - rate: the rate.
//
// Returns:
//   - [time.Duration]: the time.
func FrameTime(frames int64, rate int) time.Duration {
	return time.Duration(frames) * time.Second / time.Duration(rate)
}
