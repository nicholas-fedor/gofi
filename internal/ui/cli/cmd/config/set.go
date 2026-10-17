// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// setSetting changes key and confirms the new value, noting when it takes effect only after a restart.
//
// Parameters:
//   - ctx: bounds the write.
//   - out: where the confirmation goes.
//   - cfg: the settings.
//   - key: the setting's key.
//   - args: the new value, one argument per path of a path list.
//
// Returns:
//   - error: the write or print failure, wrapping [settings.ErrUnknownKey] or
//     [settings.ErrInvalidValue] for a value the setting does not take.
func setSetting(ctx context.Context, out io.Writer, cfg owner.SettingsWriter, key string, args []string) error {
	value, err := cfg.Set(ctx, key, args)
	if err != nil {
		return fmt.Errorf("set setting: %w", err)
	}

	return printChanged(out, []settings.Value{value})
}
