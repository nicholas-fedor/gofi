// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// ThemeKeeper reads the theme files the Import theme dialog names, keeps the themes it imports,
// and reads the themes directory again for a ui.theme the TUI does not know. Its calls run
// outside the update loop.
type ThemeKeeper interface {
	// ReadTheme reads a theme file for import, with an ID and a name no theme of taken has.
	ReadTheme(ctx context.Context, path string, taken []*theme.Theme) (*theme.Imported, error)
	// KeepTheme keeps an imported theme, so the theme picker lists it from now on.
	KeepTheme(ctx context.Context, th *theme.Theme) error
	// LoadThemes reads the themes the themes directory keeps, such as one gofi theme import kept
	// while the TUI runs.
	LoadThemes(ctx context.Context) ([]*theme.Theme, error)
}

// themeFiles keeps imported themes in the themes directory.
type themeFiles struct {
	// dir is the themes directory.
	dir string
}

// homePrefix starts a path in the user's home directory, as a shell writes it.
const homePrefix = "~/"

// The themes directory keeps the imported themes.
var _ ThemeKeeper = themeFiles{dir: ""}

// KeepTheme keeps th in the themes directory as gofi TOML.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - error: [theme.ErrThemeTaken], or the write failure.
func (f themeFiles) KeepTheme(_ context.Context, th *theme.Theme) error {
	_, err := theme.SaveDir(f.dir, th)

	return err //nolint:wrapcheck // theme errors already say what failed.
}

// LoadThemes reads the themes kept in the themes directory, as gofi reads them at start. A file
// that does not load, or whose ID a built-in theme has, is left out, and its failure returned
// with the themes read.
//
// Parameters:
//   - _: the context, which reading the directory does not need.
//
// Returns:
//   - []*theme.Theme: the themes read, by file name.
//   - error: the failures, joined, or the built-in themes' failure.
func (f themeFiles) LoadThemes(_ context.Context) ([]*theme.Theme, error) {
	builtin, err := theme.Builtin()
	if err != nil {
		return nil, err //nolint:wrapcheck // theme errors already say what failed.
	}

	return theme.LoadDir(f.dir, builtin) //nolint:wrapcheck // theme errors already say what failed.
}

// ReadTheme reads a theme file for import, a path that starts with ~/ in the user's home
// directory.
//
// Parameters:
//   - path: the file.
//   - taken: the themes there are.
//
// Returns:
//   - *theme.Imported: the theme, its adjusted copy and what changed.
//   - error: [theme.ErrUnknownFormat], an error wrapping [theme.ErrInvalidTheme], or the read
//     failure.
func (f themeFiles) ReadTheme(_ context.Context, path string, taken []*theme.Theme) (*theme.Imported, error) {
	expanded, err := expandHome(path)
	if err != nil {
		return nil, err
	}

	return theme.ReadImport(expanded, taken) //nolint:wrapcheck // theme errors already say what failed.
}

// expandHome puts the user's home directory in place of a path's leading ~/.
//
// Parameters:
//   - path: the path.
//
// Returns:
//   - string: the path, with the home directory in place of ~/.
//   - error: the failure to find the home directory.
func expandHome(path string) (string, error) {
	rest, ok := strings.CutPrefix(path, homePrefix)
	if !ok {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home directory: %w", err)
	}

	return filepath.Join(home, rest), nil
}
