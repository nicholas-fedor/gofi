// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// SettingReader reads one setting. [owner.SettingsReader] is the production implementation.
type SettingReader interface {
	// Get returns the value of key.
	Get(ctx context.Context, key string) (settings.Value, error)
}

// Settings runs fn with the settings of the data directory the checks follow. The production
// implementation reads them through [owner.ReadSettings], from the running gofi when one owns the
// directory, and else from the database without the instance lock.
type Settings func(ctx context.Context, fn func(ctx context.Context, cfg SettingReader) error) error

// Probes are what the checks reach the system through.
type Probes struct {
	// Audio opens the audio device.
	Audio AudioOpener
	// Desktop checks the session bus and its notification service.
	Desktop DesktopProbe
	// Keyring asks the OS keyring whether it answers.
	Keyring KeyringProbe
	// YouTube finds yt-dlp and the JavaScript runtimes it can use, or is nil to leave the YouTube
	// checks out.
	YouTube func(ctx context.Context) ytdlp.Toolchain
}

// prefs are the settings the checks follow.
type prefs struct {
	// backend is secrets.backend, where credentials live.
	backend string
	// rate is audio.sample_rate, the output sample rate in Hz.
	rate int
}

// The settings the checks follow.
const (
	// rateKey is the output sample rate, which the audio check opens the device at.
	rateKey = "audio.sample_rate"
	// backendKey names where credentials live, which decides whether the keyring is checked.
	backendKey = "secrets.backend"
)

// Run reads the settings the checks follow, runs every check and writes the report. A setting
// that cannot be read keeps its default, and the failure shows as a warning, so the other
// checks still run.
//
// Parameters:
//   - ctx: bounds the settings read and the checks.
//   - out: where the report goes.
//   - read: reads the settings.
//   - probes: what the checks reach the system through.
//
// Returns:
//   - error: [ErrChecksFailed] when any check failed, or the failure to write the report.
func Run(ctx context.Context, out io.Writer, read Settings, probes *Probes) error {
	current, err := readPrefs(ctx, read)

	checks := make([]Check, 0, 8) //nolint:mnd // One settings warning, the four checks and YouTube's three.
	if err != nil {
		checks = append(checks, Check{
			Err: nil, Name: "settings", Detail: "", Warn: "not read, so the checks use the defaults: " + err.Error(),
		})
	}

	checks = append(checks,
		CheckAudio(ctx, probes.Audio, current.rate),
		CheckFFmpeg(ctx),
		CheckDesktop(ctx, probes.Desktop),
		CheckKeyring(ctx, probes.Keyring, current.backend),
	)

	if probes.YouTube != nil {
		tools := probes.YouTube(ctx)

		checks = append(checks, CheckYouTube(&tools)...)
	}

	return Report(out, checks)
}

// readPrefs reads the settings the checks follow. A setting it cannot read keeps its default.
//
// Parameters:
//   - ctx: bounds the read.
//   - read: reads the settings.
//
// Returns:
//   - prefs: the settings, with the default of any not read.
//   - error: the failure to read them.
func readPrefs(ctx context.Context, read Settings) (prefs, error) {
	current := prefs{backend: secrets.BackendKeyring, rate: audio.DefaultSampleRate}

	err := read(ctx, func(ctx context.Context, cfg SettingReader) error {
		rate, err := cfg.Get(ctx, rateKey)
		if err != nil {
			return fmt.Errorf("read %s: %w", rateKey, err)
		}

		hz, err := settings.ParseSampleRate(rate.Text)
		if err != nil {
			return fmt.Errorf("read %s: %w", rateKey, err)
		}

		if hz > 0 {
			current.rate = hz
		}

		backend, err := cfg.Get(ctx, backendKey)
		if err != nil {
			return fmt.Errorf("read %s: %w", backendKey, err)
		}

		current.backend = backend.Text

		return nil
	})

	return current, err
}
