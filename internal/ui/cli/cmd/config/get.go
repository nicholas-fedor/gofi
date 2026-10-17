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

// getSetting prints the value of key. Path lists print one path per line, and an empty value prints
// nothing.
//
// Parameters:
//   - ctx: bounds the read.
//   - out: where the value goes.
//   - cfg: the settings.
//   - key: the setting's key.
//
// Returns:
//   - error: the read or print failure, wrapping [settings.ErrUnknownKey] for an unknown key.
func getSetting(ctx context.Context, out io.Writer, cfg owner.SettingsReader, key string) error {
	value, err := cfg.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("get setting: %w", err)
	}

	text := value.Display()
	if text == "" {
		return nil
	}

	return output.Line(out, "%s\n", text)
}
