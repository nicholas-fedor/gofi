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
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/format"
)

// AudioOpener opens an audio sink, as [output.Open] does in production.
type AudioOpener func(ctx context.Context, opts output.Options, src output.FrameSource) (
	output.Sink, error,
)

// DesktopProbe checks the session bus and its notification service, and names the service, as
// [notify.Probe] does in production.
type DesktopProbe func(ctx context.Context) (string, error)

// follower is an output that says whether it plays each track at its own rate and what it plays
// through, such as [output.Following].
type follower interface {
	// Follows reports whether the output plays each track at its own rate.
	Follows() bool
	// Device returns what the output plays through.
	Device() output.Device
}

// Check is the result of one check.
type Check struct {
	// Err is why the check failed, or nil when it passed. It stays out of the running gofi's answers,
	// whose checks do not fail.
	Err error `json:"-"`
	// Name is what was checked.
	Name string `json:"name"`
	// Detail describes a passing result.
	Detail string `json:"detail"`
	// Warn describes a result that works with limits, such as a missing optional tool, which does
	// not fail the report.
	Warn string `json:"warn"`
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
	// desktopTimeout bounds the desktop check.
	desktopTimeout = 5 * time.Second
	// runningTimeout bounds each wait for the running gofi, which answers nothing until it has
	// started.
	runningTimeout = 5 * time.Second
	// youTubeTimeout bounds the running gofi's YouTube checks, which run yt-dlp and its runtimes for
	// their versions.
	youTubeTimeout = 30 * time.Second
)

// errChecksFailed is returned by [Run] when any check failed.
var errChecksFailed = errors.New("some checks failed")

// Stream fills the frames passed in with silence.
//
// Parameters:
//   - dst: the frames to fill.
func (silence) Stream(dst [][2]float64) {
	clear(dst)
}

// CheckDesktop reports whether the session bus, which the media controls use, and the notification
// service answer. gofi plays without them, so their absence is a warning.
//
// Parameters:
//   - ctx: bounds the check.
//   - probe: checks the bus and the service.
//
// Returns:
//   - Check: the result.
func CheckDesktop(ctx context.Context, probe DesktopProbe) Check {
	ctx, cancel := context.WithTimeout(ctx, desktopTimeout)
	defer cancel()

	check := Check{Err: nil, Name: "desktop", Detail: "", Warn: ""}

	server, err := probe(ctx)

	switch {
	case err == nil:
		check.Detail = "session bus, notifications by " + server
	case errors.Is(err, notify.ErrUnsupported):
		check.Detail = "not used on this system"
	case errors.Is(err, notify.ErrNoService):
		check.Warn = "session bus, but no notification service"
	default:
		check.Warn = "no session bus, so no media controls"
	}

	return check
}

// checkAudio opens the audio device and plays a moment of silence, reporting any device error. For
// auto, the opener opens an output that follows each track's rate where the system has one, which
// the detail names.
//
// Parameters:
//   - ctx: bounds the check.
//   - open: opens the device.
//   - rate: the output sample rate to request, or 0 for auto.
//
// Returns:
//   - Check: the check result.
func checkAudio(ctx context.Context, open AudioOpener, rate int) Check {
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

// checkFFmpeg reports whether ffmpeg is installed for the formats gofi has no native decoder for,
// and whether it converts rates with the SoX resampler. Without it gofi still plays MP3, FLAC,
// Vorbis, and WAV, so its absence is a warning.
//
// Parameters:
//   - ctx: bounds the run that looks for the SoX resampler.
//
// Returns:
//   - Check: the result.
func checkFFmpeg(ctx context.Context) Check {
	ff, err := ffmpeg.Find(ctx, output.DefaultSampleRate)
	if err != nil {
		return ffmpegCheck("")
	}

	return ffmpegCheck(ffmpegDetail(ff))
}

// report writes one line per check and fails when any check failed.
//
// A detail can include text from another program, such as the notification service's name. report
// replaces the control characters in each detail before writing it.
//
// Parameters:
//   - w: where the report goes.
//   - checks: the checks, in the order to show them.
//
// Returns:
//   - error: that a check failed, or the write failure.
func report(w io.Writer, checks []Check) error {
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
		return errChecksFailed
	}

	return nil
}

// ffmpegCheck reports the ffmpeg found, or warns that none was. Without it gofi still plays MP3,
// FLAC, Vorbis, and WAV.
//
// Parameters:
//   - detail: the ffmpeg found, or "" when none was.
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

// ffmpegDetail says where an ffmpeg is and whether it converts rates with the SoX resampler.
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
