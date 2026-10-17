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

// resetSettings restores key, or every setting when key is "", to its default, and prints each setting
// the reset changed, noting the ones that take effect only after a restart.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - out: where the changed settings go.
//   - cfg: the settings.
//   - key: the setting's key, or "" for every setting.
//
// Returns:
//   - error: the read, write or print failure, wrapping [settings.ErrUnknownKey] for an unknown
//     key.
func resetSettings(ctx context.Context, out io.Writer, cfg owner.SettingsWriter, key string) error {
	before, err := cfg.List(ctx)
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}

	err = cfg.Reset(ctx, key)
	if err != nil {
		return fmt.Errorf("reset settings: %w", err)
	}

	var changed []settings.Value

	for _, value := range before {
		if value.Default || (key != "" && value.Def.Key != key) {
			continue
		}

		changed = append(changed, settings.Value{Text: value.Def.Default, Def: value.Def, Default: true})
	}

	return printChanged(out, changed)
}
