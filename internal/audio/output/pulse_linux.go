// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package output

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jfreymuth/pulse"
	"github.com/jfreymuth/pulse/proto"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// pulseStream is a stream of the output device at one rate over the PulseAudio protocol, which
// PipeWire speaks too.
type pulseStream struct {
	// stream is the playback stream.
	stream *pulse.PlaybackStream
	// client is the connection the stream belongs to.
	client *pulse.Client
}

// Tuning of the PulseAudio output.
const (
	// pulseLatency is how much audio the sound server holds when the options name no length,
	// as oto asks for.
	pulseLatency = 100 * time.Millisecond
	// pulseTimeout bounds each request to the sound server.
	pulseTimeout = 5 * time.Second
	// pulseStartTimeout bounds the wait for a new stream to start playing. Starting sends two
	// requests, each bounded by 5 seconds, before it waits on the sound server. So a start still
	// waiting after 15 seconds waits on the server alone, and its stream can be closed.
	pulseStartTimeout = 3 * pulseTimeout
	// pipeWire names PipeWire, which says so in its server name.
	pipeWire = "PipeWire"
	// pulseAudio names PulseAudio.
	pulseAudio = "PulseAudio"
)

var (
	// errStreamLost is the failure of a device stream the sound server closed.
	errStreamLost = errors.New("the sound server closed the stream")
	// errStartTimeout is the failure of a device stream the sound server did not start in time.
	errStartTimeout = errors.New("the sound server did not start the stream")
)

var _ deviceStream = (*pulseStream)(nil)

// OpenFollowing opens an output that follows its source's rate, through PulseAudio or PipeWire.
// It returns the output paused. It plays each stream at the rate the source asks for. The sound
// server switches the device to that rate when it can, or else resamples.
//
// Parameters:
//   - ctx: the lifetime of the output, which closes the device as it ends.
//   - opts: output configuration: the first rate, the server's buffer and the ring's.
//   - src: the frame source, called from the output's pump.
//
// Returns:
//   - *Following: the output.
//   - error: an error wrapping [ErrNoFollowing] where no sound server answers, or the failure
//     opening the first stream.
func OpenFollowing(ctx context.Context, opts Options, src FrameSource) (*Following, error) {
	client, err := pulse.NewClient(pulse.ClientApplicationName(opts.AppName), pulse.ClientTimeout(pulseTimeout))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoFollowing, err)
	}

	latency := opts.DeviceBuffer
	if latency <= 0 {
		latency = pulseLatency
	}

	open := func(rate int, fill func(samples []float32)) (deviceStream, error) {
		read := pulse.Float32Reader(func(samples []float32) (int, error) {
			fill(samples)

			return len(samples), nil
		})

		stream, openErr := client.NewPlayback(read, pulse.PlaybackStereo, pulse.PlaybackSampleRate(rate),
			pulse.PlaybackLatency(latency.Seconds()), pulse.PlaybackMediaName(opts.AppName))
		if openErr != nil {
			return nil, fmt.Errorf("open stream at %d Hz: %w", rate, openErr)
		}

		if !within(stream.Start, pulseStartTimeout) {
			stream.Close()

			return nil, fmt.Errorf("start stream at %d Hz: %w", rate, errStartTimeout)
		}

		return &pulseStream{stream: stream, client: client}, nil
	}

	out, err := newFollowingOutput(ctx, &opts, src, open, serverName(client), client.Close)
	if err != nil {
		client.Close()

		return nil, err
	}

	return out, nil
}

// Close closes the stream.
func (p *pulseStream) Close() {
	p.stream.Close()
}

// Err returns the failure of a stream the sound server closed.
//
// Returns:
//   - error: the failure that the sound server closed the stream, or nil.
func (p *pulseStream) Err() error {
	if p.stream.Closed() {
		return errStreamLost
	}

	return nil
}

// Latency returns how long the sound server's buffer of the stream takes to play.
//
// Returns:
//   - [time.Duration]: the time.
func (p *pulseStream) Latency() time.Duration {
	latency, _ := audio.FrameTime(int64(p.stream.BufferSize()), p.stream.SampleRate())

	return latency
}

// Rate returns the rate the stream runs at.
//
// Returns:
//   - int: the rate.
func (p *pulseStream) Rate() int {
	return p.stream.SampleRate()
}

// Stop stops the stream asking for frames.
func (p *pulseStream) Stop() {
	p.stream.Stop()
}

// serverName names the sound server: PipeWire, which speaks the PulseAudio protocol, or
// PulseAudio.
//
// Parameters:
//   - client: the connection.
//
// Returns:
//   - string: the name.
func serverName(client *pulse.Client) string {
	var info proto.GetServerInfoReply

	err := client.RawRequest(&proto.GetServerInfo{}, &info)
	if err == nil && strings.Contains(info.PackageName, pipeWire) {
		return pipeWire
	}

	return pulseAudio
}

// within runs start and waits for it up to limit. The call start waits on the sound server with
// no timeout of its own. A start that is still waiting then is left on its own goroutine. The
// library gives no way to end it, so it waits as long as the process runs. That is the cost of a
// sound server that never starts a stream. The output then fails rather than trying again, so it
// happens no more than twice: at a new rate, and again at the old one.
//
// Parameters:
//   - start: the call that waits.
//   - limit: how long to wait for it.
//
// Returns:
//   - bool: whether start returned in time.
func within(start func(), limit time.Duration) bool {
	done := make(chan struct{})

	go func() {
		defer close(done)

		start()
	}()

	timer := time.NewTimer(limit)
	defer timer.Stop()

	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}
