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

// RunningProbe returns checks of the gofi that runs on the data directory, as [Remote.Devices] and
// [Remote.YouTube] do, or [ipc.ErrNotRunning] when none runs.
type RunningProbe func(ctx context.Context) ([]Check, error)

// Player is the running gofi's playback controller, whose state has the output device it plays
// through.
type Player interface {
	// State returns the playback state.
	State(ctx context.Context) (playback.State, error)
}

// Remote reads the running gofi's checks over that gofi's socket. A doctor that uses it opens no second
// audio device beside the running gofi, and reports the yt-dlp that gofi finds.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// devicesResult is what the running gofi plays through.
type devicesResult struct {
	// Backend names the sound system the output plays through and its device, or "".
	Backend string `json:"backend"`
	// Format names the sample format the output sends.
	Format string `json:"format"`
	// Decoder describes the ffmpeg the running gofi decodes with or is "" when it found none.
	Decoder string `json:"decoder"`
	// SampleRate is the output rate now, in frames per second.
	SampleRate int `json:"sampleRate"`
}

var (
	// devicesMethod reports what the running gofi plays through.
	devicesMethod = ipc.Method[ipc.None, devicesResult]{Name: "doctor.devices"}
	// youTubeMethod reports the running gofi's YouTube checks.
	youTubeMethod = ipc.Method[ipc.None, []Check]{Name: "doctor.youtube"}
)

// Serve registers the doctor's methods of the running gofi. They report the output device its player
// plays through, the ffmpeg it found, and its YouTube checks.
//
// Parameters:
//   - srv: the server.
//   - player: the running gofi's playback controller.
//   - ff: the ffmpeg the running gofi decodes with, or nil when it found none.
//   - youTube: the running gofi's YouTube checks.
func Serve(srv *ipc.Server, player Player, ff *ffmpeg.Decoder, youTube YouTube) {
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
	ipc.Register(srv, youTubeMethod, func(ctx context.Context, _ ipc.None) ([]Check, error) {
		return youTube.Checks(ctx), nil
	})
}

// Devices returns the audio output and ffmpeg checks of the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Check: the audio output check and the ffmpeg check.
//   - error: the call failure.
func (r Remote) Devices(ctx context.Context) ([]Check, error) {
	found, err := ipc.Call(ctx, r.Client, devicesMethod, ipc.None{})
	if err != nil {
		return nil, err //nolint:wrapcheck // The call says what failed.
	}

	audio := Check{Err: nil, Name: "audio output", Detail: runningDetail(&found), Warn: ""}

	return []Check{audio, ffmpegCheck(found.Decoder)}, nil
}

// YouTube returns the YouTube checks of the running gofi, as [YouTube.Checks] makes them there.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Check: the checks.
//   - error: the call failure.
func (r Remote) YouTube(ctx context.Context) ([]Check, error) {
	return ipc.Call(ctx, r.Client, youTubeMethod, ipc.None{}) //nolint:wrapcheck // The call says what failed.
}

// runningDetail describes the output device the running gofi plays through, such as Speakers at
// 48000 Hz through pulse.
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
