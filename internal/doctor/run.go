// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Settings runs a function with the settings of the data directory the checks follow. In
// production, [session.ReadSettings] reads them from the running gofi when one runs on the
// directory, and else from the database without the instance lock.
type Settings func(ctx context.Context, fn func(ctx context.Context, cfg settings.Reader) error) error

// Probes are the functions the checks examine the system with.
type Probes struct {
	// Audio opens the audio device.
	Audio AudioOpener
	// Desktop checks the session bus and its notification service.
	Desktop DesktopProbe
	// Keyring asks the OS keyring whether it answers.
	Keyring KeyringProbe
	// Running returns the audio output and ffmpeg checks of the gofi that runs on the data
	// directory, such as [Remote.Devices] gives.
	//
	// It returns [ipc.ErrNotRunning] when none runs, and the doctor then opens the audio device and
	// looks for ffmpeg itself. It is nil to always do that.
	Running RunningProbe
	// RunningYouTube returns the YouTube checks of the gofi that runs on the data directory, such as
	// [Remote.YouTube] gives. The doctor calls it only after Running was answered.
	RunningYouTube RunningProbe
	// YouTube makes the YouTube checks while no gofi answers.
	YouTube YouTube
}

// prefs are the settings the checks follow.
type prefs struct {
	// backend is secrets.backend, where credentials live.
	backend string
	// rate is audio.sample_rate, the output sample rate in Hz.
	rate int
}

// Run reads the settings the checks follow.
//
// It runs every check and writes the report. While a gofi runs on the data directory, the audio
// output, ffmpeg, and YouTube checks are its own, and no second audio device is opened. A
// setting that cannot be read keeps its default, and the failure shows as a warning. A gofi that does
// not answer within 5 seconds, such as one stuck opening its audio output, fails the report.
//
// Parameters:
//   - ctx: bounds the settings read and the checks.
//   - out: where the report goes.
//   - read: reads the settings.
//   - probes: the functions the checks examine the system with.
//
// Returns:
//   - error: a failure saying some checks failed when any check failed, or the failure to write the
//     report.
func Run(ctx context.Context, out io.Writer, read Settings, probes *Probes) error {
	current, err := readPrefs(ctx, read)

	checks := make([]Check, 0, 8) //nolint:mnd // One settings warning, four checks, and YouTube's three.
	if err != nil {
		checks = append(checks, Check{
			Err: nil, Name: "settings", Detail: "", Warn: "not read, so the checks use the defaults: " + err.Error(),
		})
	}

	played, answered := devices(ctx, probes, current.rate)

	checks = append(checks, played...)
	checks = append(checks,
		CheckDesktop(ctx, probes.Desktop),
		checkKeyring(ctx, probes.Keyring, current.backend),
	)

	if answered {
		checks = append(checks, runningYouTube(ctx, probes.RunningYouTube)...)
	} else {
		checks = append(checks, probes.YouTube.Checks(ctx)...)
	}

	return report(out, checks)
}

// readPrefs reads the settings the checks follow, for up to 5 seconds. A setting it cannot read keeps
// its default.
//
// Parameters:
//   - ctx: bounds the read.
//   - read: reads the settings.
//
// Returns:
//   - prefs: the settings, with the default of any not read.
//   - error: the failure to read them.
func readPrefs(ctx context.Context, read Settings) (prefs, error) {
	ctx, cancel := context.WithTimeout(ctx, runningTimeout)
	defer cancel()

	current := prefs{backend: secrets.BackendKeyring, rate: output.DefaultSampleRate}

	err := read(ctx, func(ctx context.Context, cfg settings.Reader) error {
		rate, err := settings.Get(ctx, cfg, settings.SampleRate)
		if err != nil {
			return fmt.Errorf("read %s: %w", settings.SampleRate.Name(), err)
		}

		hz, err := settings.ParseSampleRate(rate)
		if err != nil {
			return fmt.Errorf("read %s: %w", settings.SampleRate.Name(), err)
		}

		current.rate = hz

		backend, err := settings.Get(ctx, cfg, settings.SecretsBackend)
		if err != nil {
			return fmt.Errorf("read %s: %w", settings.SecretsBackend.Name(), err)
		}

		current.backend = backend

		return nil
	})

	return current, err
}

// devices checks the running gofi's audio output and ffmpeg. When none runs, it checks this
// system's and opens the audio device at rate.
//
// Parameters:
//   - ctx: bounds the checks.
//   - probes: the functions the checks examine the system and the running gofi with.
//   - rate: the output sample rate to open the device at, or 0 for auto.
//
// Returns:
//   - []Check: the audio output check and the ffmpeg check, or a failing check of the running gofi
//     that could not be asked or did not answer within 5 seconds.
//   - bool: whether a running gofi answered.
func devices(ctx context.Context, probes *Probes, rate int) ([]Check, bool) {
	if probes.Running != nil {
		askCtx, cancel := context.WithTimeout(ctx, runningTimeout)
		defer cancel()

		found, err := probes.Running(askCtx)

		switch {
		case err == nil:
			return found, true
		case !errors.Is(err, ipc.ErrNotRunning):
			return []Check{{Err: err, Name: "running gofi", Detail: "", Warn: ""}}, false
		default:
			// The doctor checks for itself when gofi is not running.
		}
	}

	return []Check{checkAudio(ctx, probes.Audio, rate), checkFFmpeg(ctx)}, false
}

// runningYouTube returns the running gofi's YouTube checks, waiting up to 30 seconds for the programs
// it runs.
//
// Parameters:
//   - ctx: bounds the call.
//   - probe: asks the running gofi.
//
// Returns:
//   - []Check: the checks, or a warning when the running gofi does not give them.
func runningYouTube(ctx context.Context, probe RunningProbe) []Check {
	ctx, cancel := context.WithTimeout(ctx, youTubeTimeout)
	defer cancel()

	found, err := probe(ctx)
	if err != nil {
		return []Check{{Err: nil, Name: ytdlpName, Detail: "", Warn: "not checked: " + err.Error()}}
	}

	return found
}
