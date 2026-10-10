// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/notify"
)

// NewCommand creates the doctor command.
func NewCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that gofi can run on this system",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			checks := []doctor.Check{
				doctor.CheckAudio(cmd.Context(), openAudio, audio.DefaultSampleRate),
				doctor.CheckFFmpeg(),
				doctor.CheckDesktop(cmd.Context(), notify.Probe),
			}

			return doctor.Report(cmd.OutOrStdout(), checks)
		},
	}
}

// openAudio opens the audio device as a [audio.Sink] for the doctor check.
//
//nolint:ireturn // It satisfies [doctor.AudioOpener], which returns the [audio.Sink] interface.
func openAudio(ctx context.Context, opts audio.Options, src audio.FrameSource) (audio.Sink, error) {
	out, err := audio.Open(ctx, opts, src)
	if err != nil {
		return nil, fmt.Errorf("probe audio: %w", err)
	}

	return out, nil
}
