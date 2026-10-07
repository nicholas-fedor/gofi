// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package settingscli prints and changes settings for the config commands.
package settingscli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

const (
	// columnGap is the space between table columns.
	columnGap = 2
	// exportMode keeps exported settings private, since they include library paths.
	exportMode = 0o600
)

// List prints every setting as a table of key, value and notes.
func List(ctx context.Context, out io.Writer, cfg *settings.Settings) error {
	values, err := cfg.List(ctx)
	if err != nil {
		return fmt.Errorf("list settings: %w", err)
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for _, value := range values {
		shown := strings.ReplaceAll(value.Display(), "\n", ", ")
		if shown == "" {
			shown = "(none)"
		}

		note := ""
		if value.Default {
			note = "default"
		}

		_, err = fmt.Fprintf(table, "%s\t%s\t%s\n", value.Def.Key, shown, note)
		if err != nil {
			return fmt.Errorf("print settings: %w", err)
		}
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("print settings: %w", err)
	}

	return nil
}

// Get prints the value of key. Path lists print one path per line.
func Get(ctx context.Context, out io.Writer, cfg *settings.Settings, key string) error {
	value, err := cfg.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("get setting: %w", err)
	}

	shown := value.Display()
	if shown == "" {
		return nil
	}

	_, err = fmt.Fprintln(out, shown)
	if err != nil {
		return fmt.Errorf("print setting: %w", err)
	}

	return nil
}

// Set changes key and confirms the new value.
func Set(
	ctx context.Context,
	out io.Writer,
	cfg *settings.Settings,
	key string,
	args []string,
) error {
	// Path lists take one value per argument.
	value, err := cfg.Set(ctx, key, args)
	if err != nil {
		return fmt.Errorf("set setting: %w", err)
	}

	shown := strings.ReplaceAll(value.Display(), "\n", ", ")
	if value.Def.Restart {
		shown += " (applies after restart)"
	}

	_, err = fmt.Fprintf(out, "%s = %s\n", key, shown)
	if err != nil {
		return fmt.Errorf("print setting: %w", err)
	}

	return nil
}

// Export writes the settings as TOML to path, or to out when path is empty.
func Export(ctx context.Context, out io.Writer, cfg *settings.Settings, path string) error {
	if path == "" {
		err := cfg.Export(ctx, out)
		if err != nil {
			return fmt.Errorf("write settings: %w", err)
		}

		return nil
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, exportMode)
	if err != nil {
		return fmt.Errorf("export settings: %w", err)
	}

	err = cfg.Export(ctx, file)
	if err != nil {
		_ = file.Close()

		return fmt.Errorf("write settings: %w", err)
	}

	err = file.Close()
	if err != nil {
		return fmt.Errorf("export settings: %w", err)
	}

	return nil
}

// Import applies the TOML settings file at path and reports how many settings it set.
func Import(ctx context.Context, out io.Writer, cfg *settings.Settings, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("import settings: %w", err)
	}

	defer file.Close()

	keys, err := cfg.Import(ctx, file)
	if err != nil {
		return fmt.Errorf("read settings file: %w", err)
	}

	_, err = fmt.Fprintf(out, "imported %d settings\n", len(keys))
	if err != nil {
		return fmt.Errorf("print result: %w", err)
	}

	return nil
}
