// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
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
		Long: "Check what gofi needs on this system. It checks the audio output at the audio.sample_rate " +
			"setting and ffmpeg for the formats gofi has no decoder of its own for. It checks the session bus " +
			"for media controls and notifications. Unless secrets.backend is file, it checks the OS keyring " +
			"(Secret Service, the macOS Keychain or Windows Credential Manager). " +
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
