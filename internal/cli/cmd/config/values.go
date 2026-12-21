// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"io"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Shown values.
const (
	// restartNote follows a changed setting that takes effect only once gofi starts again.
	restartNote = " (takes effect after a restart)"
	// noneShown stands for an empty value, such as no music folders.
	noneShown = "(none)"
)

// printChanged prints each changed setting as key = value, noting the ones that take effect only
// after a restart.
//
// Parameters:
//   - out: where the lines go.
//   - values: the settings, with their new values.
//
// Returns:
//   - error: the print failure.
func printChanged(out io.Writer, values []settings.Value) error {
	for i := range values {
		line := values[i].Def.Key + " = " + shown(&values[i])
		if values[i].Def.Restart {
			line += restartNote
		}

		err := output.Line(out, "%s\n", line)
		if err != nil {
			return err
		}
	}

	return nil
}

// shown returns a value as one line. A path list is joined by commas, and an empty value is
// "(none)".
//
// Parameters:
//   - value: the value.
//
// Returns:
//   - string: the line.
func shown(value *settings.Value) string {
	text := strings.ReplaceAll(value.Display(), "\n", ", ")
	if text == "" {
		return noneShown
	}

	return text
}
