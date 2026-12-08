// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// RunningProbe returns the audio output and ffmpeg checks of the gofi that runs on the data
// directory, or [ipc.ErrNotRunning] when none runs. [Remote.Checks] gives them.
type RunningProbe func(ctx context.Context) ([]Check, error)

// Player is the running gofi's playback controller, whose state names the output device it
// plays through.
type Player interface {
	// State returns the playback state.
	State(ctx context.Context) (playback.State, error)
}

// Remote reads what the running gofi plays through, over that gofi's socket. A doctor that uses
// it opens no second audio device beside the running gofi.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// devicesResult is what the running gofi plays through, as it is sent over the socket.
type devicesResult struct {
	// Backend names the sound system the output plays through and its device, or "".
	Backend string `json:"backend"`
	// Format names the sample format the output sends.
	Format string `json:"format"`
	// Decoder describes the ffmpeg the running gofi decodes with, as the ffmpeg check shows it, or
	// is "" when it found none.
	Decoder string `json:"decoder"`
	// SampleRate is the output rate now, in frames per second.
	SampleRate int `json:"sampleRate"`
}

// devicesMethod reports what the running gofi plays through.
var devicesMethod = ipc.Method[ipc.None, devicesResult]{Name: "doctor.devices"}

// Serve registers the doctor's method of the running gofi, which reports the output device its
// player plays through and the ffmpeg it found.
//
// Parameters:
//   - srv: the server.
//   - player: the running gofi's playback controller.
//   - ff: the ffmpeg the running gofi decodes with, or nil when it found none.
func Serve(srv *ipc.Server, player Player, ff *ffmpeg.Decoder) {
	ipc.Register(srv, devicesMethod, func(ctx context.Context, _ ipc.None) (devicesResult, error) {
		st, err := player.State(ctx)
		if err != nil {
			return devicesResult{}, fmt.Errorf("read the output: %w", err)
		}

		return devicesResult{
			Backend: st.Output.Backend, Format: st.Output.Format, Decoder: ffmpegDetail(ff),
			SampleRate: st.Output.SampleRate,
		}, nil
	})
}

// Checks returns the audio output and ffmpeg checks of the running gofi, as it plays through them.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Check: the audio output check and the ffmpeg check.
//   - error: the call failure.
func (r Remote) Checks(ctx context.Context) ([]Check, error) {
	found, err := ipc.Call(ctx, r.Client, devicesMethod, ipc.None{})
	if err != nil {
		return nil, err //nolint:wrapcheck // The call says what failed.
	}

	audio := Check{Err: nil, Name: "audio output", Detail: runningDetail(&found), Warn: ""}

	return []Check{audio, ffmpegCheck(found.Decoder)}, nil
}

// runningDetail describes the output device the running gofi plays through, such as
// "pulse: Speakers, 48000 Hz, stereo, float32, in the running gofi".
//
// Parameters:
//   - found: what the running gofi plays through.
//
// Returns:
//   - string: the description.
func runningDetail(found *devicesResult) string {
	parts := make([]string, 0, 5) //nolint:mnd // The backend, the rate, the channels, the format and the owner.

	if found.Backend != "" {
		parts = append(parts, found.Backend)
	}

	parts = append(parts, strconv.Itoa(found.SampleRate)+" Hz", "stereo")

	if found.Format != "" {
		parts = append(parts, found.Format)
	}

	return strings.Join(append(parts, "in the running gofi"), ", ")
}
