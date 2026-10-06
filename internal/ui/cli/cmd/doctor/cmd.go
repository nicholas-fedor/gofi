// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package doctor provides the CLI command that checks the system.
package doctor

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/doctor"
)

// NewCommand creates the doctor command.
func NewCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that gofi can run on this system",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			checks := []doctor.Check{
				doctor.CheckAudio(cmd.Context(), audio.Open, audio.DefaultSampleRate),
			}

			return doctor.Report(cmd.OutOrStdout(), checks)
		},
	}
}
