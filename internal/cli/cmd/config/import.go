// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// maxImport is the largest settings file an import reads, far above any file an export writes.
const maxImport = 256 << 10

// errImportTooLarge is returned for a settings file larger than any export.
var errImportTooLarge = errors.New("settings file is too large")

// importSettings applies the TOML settings file at path in one write. It reports how many
// settings it set, then each changed setting that takes effect only after a restart. A file from
// elsewhere must not set a setting that would run a command, so such a setting is left out and
// named.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - out: where the report goes.
//   - cfg: the settings.
//   - path: the settings file.
//
// Returns:
//   - error: the file, read, write or print failure, or a refusal of a file larger
//     than any export. For a failure wrapping [settings.ErrUnknownKey] or
//     [settings.ErrInvalidValue], nothing was written.
func importSettings(ctx context.Context, out io.Writer, cfg settings.Service, path string) error {
	values, err := readImport(path)
	if err != nil {
		return err
	}

	for _, key := range settings.DropCommands(values) {
		err = output.Line(out, "%s was not imported, since it runs a command: set it in Settings or with "+
			"gofi config set\n", key)
		if err != nil {
			return err
		}
	}

	before, err := cfg.List(ctx)
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}

	keys, err := cfg.SetAll(ctx, values)
	if err != nil {
		return fmt.Errorf("import settings: %w", err)
	}

	after, err := cfg.List(ctx)
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}

	err = output.Line(out, "imported %d settings\n", len(keys))
	if err != nil {
		return err
	}

	return printChanged(out, restartChanges(before, after))
}

// readImport reads the settings file at path into each setting's arguments.
//
// Parameters:
//   - path: the settings file.
//
// Returns:
//   - map[string][]string: the arguments of each setting, by key.
//   - error: the file failure, a refusal of a file too large, or the TOML failure.
func readImport(path string) (map[string][]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("import settings: %w", err)
	}

	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxImport+1))
	if err != nil {
		return nil, fmt.Errorf("import settings: %w", err)
	}

	if len(data) > maxImport {
		return nil, fmt.Errorf("import settings: %w: %s", errImportTooLarge, path)
	}

	values, err := settings.ReadTOML(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read settings file: %w", err)
	}

	return values, nil
}

// restartChanges returns the settings whose values differ between two lists, and which take
// effect only after a restart.
//
// Parameters:
//   - before: the settings before a change.
//   - after: the settings after it.
//
// Returns:
//   - []settings.Value: the changed settings, as after holds them, in its order.
func restartChanges(before, after []settings.Value) []settings.Value {
	was := make(map[string]string, len(before))
	for _, value := range before {
		was[value.Def.Key] = value.Text
	}

	var changed []settings.Value

	for _, value := range after {
		if text, ok := was[value.Def.Key]; value.Def.Restart && (!ok || text != value.Text) {
			changed = append(changed, value)
		}
	}

	return changed
}
