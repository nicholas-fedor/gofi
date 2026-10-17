// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// exportMode keeps exported settings private, since they include library paths.
const exportMode = 0o600

// stdoutPath names standard output as the file to export to.
const stdoutPath = "-"

// exportSettings writes the settings as TOML to path, or to out when path is empty or -. A file is written
// with exportMode permissions, since the settings include library paths.
//
// Parameters:
//   - ctx: bounds the read.
//   - out: where the TOML goes when path is empty or -.
//   - cfg: the settings.
//   - path: the file to write, or "" or - for out.
//
// Returns:
//   - error: the read, write or file failure.
func exportSettings(ctx context.Context, out io.Writer, cfg owner.SettingsReader, path string) error {
	values, err := cfg.List(ctx)
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}

	if path == "" || path == stdoutPath {
		err = settings.WriteTOML(out, values)
		if err != nil {
			return fmt.Errorf("write settings: %w", err)
		}

		return nil
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, exportMode)
	if err != nil {
		return fmt.Errorf("export settings: %w", err)
	}

	err = settings.WriteTOML(file, values)
	if err != nil {
		return errors.Join(fmt.Errorf("write settings: %w", err), file.Close())
	}

	err = file.Close()
	if err != nil {
		return fmt.Errorf("export settings: %w", err)
	}

	return nil
}
