// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/format"
)

// AudioOpener opens an audio sink. [output.Open] is the production implementation.
type AudioOpener func(ctx context.Context, opts output.Options, src output.FrameSource) (
	output.Sink, error,
)

// follower is an output that says whether it plays each track at its own rate and what it plays
// through. [output.Following] is one.
type follower interface {
	// Follows reports whether the output plays each track at its own rate.
	Follows() bool
	// Device returns what the output plays through.
	Device() output.Device
}

// Check is the result of one check.
type Check struct {
	// Err is why the check failed, or nil when it passed.
	Err error
	// Name is what was checked.
	Name string
	// Detail describes a passing result.
	Detail string
	// Warn describes a result that works with limits, such as a missing optional tool. It does
	// not fail the report.
	Warn string
}

// silence is a frame source that produces silence.
type silence struct{}

const (
	// audioTimeout bounds how long opening the audio device may take.
	audioTimeout = 5 * time.Second
	// audioProbe is how long silence is played to confirm the device accepts audio.
	audioProbe = 200 * time.Millisecond
	// columnGap is the space between report columns.
	columnGap = 2
)

// ErrChecksFailed is returned by [Report] when any check failed.
var ErrChecksFailed = errors.New("some checks failed")

// Stream fills dst with silence.
func (silence) Stream(dst [][2]float64) {
	clear(dst)
}

// CheckAudio opens the audio device and plays a moment of silence. It reports any device error.
// For auto, the opener opens an output that follows each track's rate where the system has one.
// The detail names that output.
//
// Params:
//   - ctx: bounds the check.
//   - open: opens the device.
//   - rate: the output sample rate to request, or 0 for auto.
//
// Returns:
//   - The check result.
func CheckAudio(ctx context.Context, open AudioOpener, rate int) Check {
	check := Check{Err: nil, Name: "audio output", Detail: "", Warn: ""}

	ctx, cancel := context.WithTimeout(ctx, audioTimeout)
	defer cancel()

	opts := output.Options{AppName: build.Name, SampleRate: rate, DeviceBuffer: 0, StreamBuffer: 0}

	sink, err := open(ctx, opts, silence{})
	if err != nil {
		check.Err = err

		return check
	}

	sink.Play()

	select {
	case <-time.After(audioProbe):
	case <-ctx.Done():
	}

	sink.Pause()

	err = errors.Join(sink.Err(), ctx.Err())
	if err != nil {
		check.Err = err

		return check
	}

	check.Detail = fmt.Sprintf("%d Hz, stereo, float32", sink.SampleRate())

	if following, ok := sink.(follower); ok && following.Follows() {
		check.Detail = following.Device().Backend + ", each track at its own rate, stereo, float32"
	}

	return check
}

// CheckFFmpeg reports whether ffmpeg is installed for the formats gofi has no native decoder
// for, and whether it converts rates with the SoX resampler. Without it gofi still plays MP3,
// FLAC, Vorbis and WAV, so its absence is a warning.
//
// Parameters:
//   - ctx: bounds the run that looks for the SoX resampler.
//
// Returns:
//   - Check: the result.
func CheckFFmpeg(ctx context.Context) Check {
	ff, err := ffmpeg.Find(ctx, output.DefaultSampleRate)
	if err != nil {
		return ffmpegCheck("")
	}

	return ffmpegCheck(ffmpegDetail(ff))
}

// Report writes one line per check and returns [ErrChecksFailed] when any failed. A detail can
// hold what another program said, such as the notification service's name. Report replaces its
// control characters before it reaches the terminal.
func Report(w io.Writer, checks []Check) error {
	table := tabwriter.NewWriter(w, 0, 0, columnGap, ' ', 0)
	failed := false

	for _, check := range checks {
		status, detail := "ok", check.Detail

		switch {
		case check.Err != nil:
			status, detail = "FAIL", check.Err.Error()
			failed = true
		case check.Warn != "":
			status, detail = "warn", check.Warn
		default:
			// A pass shows its detail.
		}

		_, err := fmt.Fprintf(table, "%s\t%s\t%s\n", status, check.Name, format.Printable(detail, ""))
		if err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}

	err := table.Flush()
	if err != nil {
		return fmt.Errorf("write report: %w", err)
	}

	if failed {
		return ErrChecksFailed
	}

	return nil
}

// ffmpegCheck reports the ffmpeg found, or warns that none was. Without it gofi still plays MP3,
// FLAC, Vorbis and WAV.
//
// Parameters:
//   - detail: the ffmpeg found, as ffmpegDetail describes it, or "" when none was.
//
// Returns:
//   - Check: the result.
func ffmpegCheck(detail string) Check {
	if detail == "" {
		return Check{
			Err: nil, Name: "ffmpeg", Detail: "",
			Warn: "not installed, so AAC, M4A, Opus and some radio stations will not play",
		}
	}

	return Check{Err: nil, Name: "ffmpeg", Detail: detail, Warn: ""}
}

// ffmpegDetail describes an ffmpeg: where it is, and whether it converts rates with the SoX
// resampler.
//
// Parameters:
//   - ff: the ffmpeg, or nil when none was found.
//
// Returns:
//   - string: the description, or "" for none.
func ffmpegDetail(ff *ffmpeg.Decoder) string {
	if ff == nil {
		return ""
	}

	if ff.Soxr() {
		return ff.Path() + ", resamples with soxr"
	}

	return ff.Path()
}
