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

// NewCommand creates the doctor command.
//
// While gofi runs, the command reports the audio device, the ffmpeg, and the yt-dlp the running gofi
// plays with. Otherwise it opens the audio device at the audio.sample_rate setting and looks for ffmpeg
// and yt-dlp itself.
// It checks the OS keyring unless secrets.backend names the encrypted file.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory selects the settings.
//
// Returns:
//   - *cobra.Command: the doctor command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that gofi can run on this system",
		Long: "Check the audio output, ffmpeg, the desktop session, the OS keyring, and yt-dlp. A warning turns " +
			"off one feature. A failure needs fixing.\n\n" +
			"While gofi runs, doctor reports the audio output, ffmpeg, and yt-dlp it uses. The keyring check " +
			"reads no credentials.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			probes := &doctor.Probes{
				Audio: openAudio, Desktop: notify.Probe, Keyring: secrets.NewKeyring(0).Check,
				Running:        askRunning(rootFlags.DataDir, doctor.Remote.Devices),
				RunningYouTube: askRunning(rootFlags.DataDir, doctor.Remote.YouTube),
				YouTube: doctor.YouTube{
					Ytdlp: ytdlp.Installed(), Accounts: listAccounts(rootFlags.DataDir),
				},
			}

			return doctor.Run(cmd.Context(), cmd.OutOrStdout(), readSettings(rootFlags.DataDir), probes)
		},
	}
}
