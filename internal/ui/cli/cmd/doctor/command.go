// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// NewCommand creates the doctor command. While gofi runs, it asks it for the audio device and the
// ffmpeg it plays with. Otherwise it opens the audio device at the audio.sample_rate setting and
// looks for ffmpeg itself. It checks the OS keyring unless secrets.backend names the encrypted
// file.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the settings.
//
// Returns:
//   - *cobra.Command: the doctor command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that gofi can run on this system",
		Long: "Check the audio output at the audio.sample_rate setting, ffmpeg for the formats gofi has no " +
			"decoder of its own for, the session bus for media controls and notifications, and the OS keyring " +
			"(Secret Service, the macOS Keychain or Windows Credential Manager) unless secrets.backend is file. " +
			"While gofi runs, the audio output and ffmpeg are the ones it plays with, and doctor opens no " +
			"second audio device. The keyring check reads only an item gofi never writes, so it reads no " +
			"credential and writes nothing. A locked keyring may ask to be unlocked, as it does when gofi " +
			"starts. For YouTube, it reports yt-dlp, its yt-dlp-ejs scripts and the JavaScript runtimes " +
			"yt-dlp can use, as warnings only.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			probes := &doctor.Probes{
				Audio: openAudio, Desktop: notify.Probe, Keyring: secrets.NewKeyring(0).Check,
				Running: askRunning(rootFlags.DataDir), YouTube: ytdlp.Probe,
			}

			return doctor.Run(cmd.Context(), cmd.OutOrStdout(), readSettings(rootFlags.DataDir), probes)
		},
	}
}

// openAudio opens the audio device as a [output.Sink] for the doctor check, as playback opens
// it. For auto, it opens an output that follows each track's rate where the system has one.
// Where the system has none, it opens the device at the default rate.
//
//nolint:ireturn // It satisfies [doctor.AudioOpener], which returns the [output.Sink] interface.
func openAudio(ctx context.Context, opts output.Options, src output.FrameSource) (output.Sink, error) {
	if opts.SampleRate <= 0 {
		opts.SampleRate = output.DefaultSampleRate

		following, err := output.OpenFollowing(ctx, opts, src)
		if err == nil {
			return following, nil
		}
	}

	out, err := output.Open(ctx, opts, src)
	if err != nil {
		return nil, fmt.Errorf("probe audio: %w", err)
	}

	return out, nil
}

// askRunning returns how the doctor asks the gofi that runs on a data directory for its audio
// output and ffmpeg checks, through [owner.Running].
//
// Parameters:
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - doctor.RunningProbe: the ask, which returns [ipc.ErrNotRunning] when no gofi runs.
func askRunning(dataDir string) doctor.RunningProbe {
	return func(ctx context.Context) ([]doctor.Check, error) {
		var checks []doctor.Check

		err := owner.Running(ctx, dataDir, func(ctx context.Context, client *ipc.Client) error {
			found, err := doctor.Remote{Client: client}.Checks(ctx)
			if err != nil {
				return fmt.Errorf("ask the running gofi: %w", err)
			}

			checks = found

			return nil
		})

		return checks, err //nolint:wrapcheck // The doctor checks for ipc.ErrNotRunning as it is.
	}
}

// readSettings returns how the doctor reads the settings of a data directory, through
// [owner.ReadSettings].
//
// Parameters:
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - doctor.Settings: the reader.
func readSettings(dataDir string) doctor.Settings {
	return func(ctx context.Context, fn func(ctx context.Context, cfg settings.Reader) error) error {
		return owner.ReadSettings(ctx, dataDir, func(ctx context.Context, cfg settings.Lister) error {
			return fn(ctx, cfg)
		})
	}
}
