// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package debug defines CLI flags used by the debug commands.
package debug

import (
	"github.com/spf13/pflag"
)

// PlayFlags contains flags for the debug play command.
type PlayFlags struct {
	// SampleRate is the output sample rate, or 0 to use the audio.sample_rate setting.
	SampleRate int
}

// Bind attaches the debug play flags to the provided flag set.
func (pf *PlayFlags) Bind(flags *pflag.FlagSet) {
	// --rate: Output sample rate in Hz
	flags.IntVar(
		&pf.SampleRate,
		"rate",
		0,
		"Output sample rate in Hz (default from the audio.sample_rate setting)",
	)
}
