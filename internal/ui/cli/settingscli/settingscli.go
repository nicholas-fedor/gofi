// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settingscli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Reader reads settings: those of the running gofi over its socket, or those in the database
// while no gofi runs.
type Reader interface {
	// Get returns the value of key.
	Get(ctx context.Context, key string) (settings.Value, error)
	// List returns every setting's value, in registry order.
	List(ctx context.Context) ([]settings.Value, error)
}

// Writer changes settings: through the running gofi, so that it applies them at once, or in the
// database while no gofi runs.
type Writer interface {
	Reader
	// Set validates args for key and stores the result.
	Set(ctx context.Context, key string, args []string) (settings.Value, error)
	// Reset restores key to its default, or every setting when key is "".
	Reset(ctx context.Context, key string) error
	// SetAll validates and stores several settings in one write, returning the keys set.
	SetAll(ctx context.Context, values map[string][]string) ([]string, error)
}

const (
	// columnGap is the space between table columns.
	columnGap = 2
	// exportMode keeps exported settings private, since they include library paths.
	exportMode = 0o600
	// maxImport is the largest settings file import reads, far above any file export writes.
	maxImport = 256 << 10
	// restartNote follows a changed setting that takes effect only once gofi starts again.
	restartNote = " (takes effect after a restart)"
	// noneShown stands for an empty value, such as no music folders.
	noneShown = "(none)"
	// stdoutPath names standard output as the file to export to.
	stdoutPath = "-"
)

// ErrImportTooLarge is returned for a settings file larger than any export.
var ErrImportTooLarge = errors.New("settings file is too large")

// The settings in the database are what the commands read and change while no gofi runs.
var _ Writer = (*settings.Settings)(nil)

// List prints every setting as a table of key, value and notes.
//
// Parameters:
//   - ctx: bounds the read.
//   - out: where the table goes.
//   - cfg: the settings.
//
// Returns:
//   - error: the read or print failure.
func List(ctx context.Context, out io.Writer, cfg Reader) error {
	values, err := cfg.List(ctx)
	if err != nil {
		return fmt.Errorf("list settings: %w", err)
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for i := range values {
		note := ""
		if values[i].Default {
			note = "default"
		}

		_, err = fmt.Fprintf(table, "%s\t%s\t%s\n", values[i].Def.Key, shown(&values[i]), note)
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

// Get prints the value of key. Path lists print one path per line, and an empty value prints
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
func Get(ctx context.Context, out io.Writer, cfg Reader, key string) error {
	value, err := cfg.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("get setting: %w", err)
	}

	text := value.Display()
	if text == "" {
		return nil
	}

	_, err = fmt.Fprintln(out, text)
	if err != nil {
		return fmt.Errorf("print setting: %w", err)
	}

	return nil
}

// Set changes key and confirms the new value, noting when it takes effect only after a restart.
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
func Set(ctx context.Context, out io.Writer, cfg Writer, key string, args []string) error {
	value, err := cfg.Set(ctx, key, args)
	if err != nil {
		return fmt.Errorf("set setting: %w", err)
	}

	return printChanged(out, []settings.Value{value})
}

// Reset restores key, or every setting when key is "", to its default, and prints each setting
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
func Reset(ctx context.Context, out io.Writer, cfg Writer, key string) error {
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

// Export writes the settings as TOML to path, or to out when path is empty or -. A file is written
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
func Export(ctx context.Context, out io.Writer, cfg Reader, path string) error {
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

// Import applies the TOML settings file at path in one write and reports how many settings it
// set, then each changed setting that takes effect only after a restart.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - out: where the report goes.
//   - cfg: the settings.
//   - path: the settings file.
//
// Returns:
//   - error: the file, read, write or print failure, [ErrImportTooLarge] for a file larger than
//     any export, or a failure wrapping [settings.ErrUnknownKey] or [settings.ErrInvalidValue],
//     in which case nothing was written.
func Import(ctx context.Context, out io.Writer, cfg Writer, path string) error {
	values, err := readImport(path)
	if err != nil {
		return err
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

	_, err = fmt.Fprintf(out, "imported %d settings\n", len(keys))
	if err != nil {
		return fmt.Errorf("print result: %w", err)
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
//   - error: the file failure, [ErrImportTooLarge], or the TOML failure.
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
		return nil, fmt.Errorf("import settings: %w: %s", ErrImportTooLarge, path)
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

		_, err := fmt.Fprintln(out, line)
		if err != nil {
			return fmt.Errorf("print setting: %w", err)
		}
	}

	return nil
}

// shown returns a value as one line: path lists joined by commas, and an empty value as
// noneShown.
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
