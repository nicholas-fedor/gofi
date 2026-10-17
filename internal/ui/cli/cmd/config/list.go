// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// listSettings prints every setting as a table of key, value and notes.
//
// Parameters:
//   - ctx: bounds the read.
//   - out: where the table goes.
//   - cfg: the settings.
//
// Returns:
//   - error: the read or print failure.
func listSettings(ctx context.Context, out io.Writer, cfg owner.SettingsReader) error {
	values, err := cfg.List(ctx)
	if err != nil {
		return fmt.Errorf("list settings: %w", err)
	}

	table := output.NewTable(out)

	for i := range values {
		note := ""
		if values[i].Default {
			note = "default"
		}

		table.Row(values[i].Def.Key, shown(&values[i]), note)
	}

	return table.Flush()
}
