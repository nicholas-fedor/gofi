// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// ThemeKeeper reads the theme files the Import theme dialog names, keeps the themes it imports
// and the themes the theme editor saves, writes the themes the Settings view exports, and reads
// the themes directory again for a ui.theme the TUI does not know. Its calls run outside the
// update loop.
type ThemeKeeper interface {
	// ReadTheme reads a theme file for import, with an ID and a name no theme of taken has.
	ReadTheme(ctx context.Context, path string, taken []*theme.Theme) (*theme.Imported, error)
	// KeepTheme keeps an imported theme, so the theme picker lists it from now on.
	KeepTheme(ctx context.Context, th *theme.Theme) error
	// CreateTheme keeps a theme the theme editor made, in a new file, and returns the file's
	// path.
	CreateTheme(ctx context.Context, th *theme.Theme) (string, error)
	// ReplaceTheme keeps a theme the theme editor changed, over its own file, and returns the
	// file's path.
	ReplaceTheme(ctx context.Context, th *theme.Theme) (string, error)
	// ExportTheme writes a theme as gofi TOML, as gofi theme export does, and returns the path
	// of the file.
	ExportTheme(ctx context.Context, th *theme.Theme) (string, error)
	// LoadThemes reads the themes the themes directory keeps, such as one gofi theme import kept
	// while the TUI runs.
	LoadThemes(ctx context.Context) ([]*theme.Theme, error)
}

// themeFiles keeps imported themes in the themes directory, and writes exported themes to its
// exported folder.
type themeFiles struct {
	// dir is the themes directory.
	dir string
}

// Where exported themes go, and the paths shown for them.
const (
	// homePrefix starts a path in the user's home directory, as a shell writes it.
	homePrefix = "~/"
	// exportDir is the folder of the themes directory that exported themes go to. gofi reads
	// only the files of the themes directory itself as kept themes, so an exported built-in
	// theme never collides there with the built-in theme of its ID.
	exportDir = "exported"
	// exportExt is the extension of an exported theme.
	exportExt = ".toml"
	// exportDirMode is the mode of the exported folder, which only the user can open.
	exportDirMode = 0o700
	// exportFileMode is the mode of an exported theme, which only the user can read, as gofi
	// theme export writes it.
	exportFileMode = 0o600
)

// The themes directory keeps the imported themes.
var _ ThemeKeeper = themeFiles{dir: ""}

// CreateTheme keeps th in the themes directory as gofi TOML, in a new file named by its ID.
//
// Parameters:
//   - _: the context, which writing the file does not need.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: [theme.ErrThemeTaken] for a file that is there already, or the write failure.
func (f themeFiles) CreateTheme(_ context.Context, th *theme.Theme) (string, error) {
	return theme.SaveDir(f.dir, th) //nolint:wrapcheck // theme errors already say what failed.
}

// ExportTheme writes th as gofi TOML to the themes directory's exported folder, in a file named
// by its ID, which only the user can read. The folder is made when it is not there, and a theme
// exported before is written again.
//
// Parameters:
//   - _: the context, which writing the file does not need.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: the write failure.
func (f themeFiles) ExportTheme(_ context.Context, th *theme.Theme) (string, error) {
	dir := filepath.Join(f.dir, exportDir)

	err := os.MkdirAll(dir, exportDirMode)
	if err != nil {
		return "", fmt.Errorf("export theme: %w", err)
	}

	path := filepath.Join(dir, th.ID+exportExt)

	err = os.WriteFile(path, th.Encode(), exportFileMode)
	if err != nil {
		return "", fmt.Errorf("export theme %s: %w", th.ID, err)
	}

	return path, nil
}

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

// ReplaceTheme keeps th in the themes directory as gofi TOML, over the file named by its ID.
//
// Parameters:
//   - _: the context, which writing the file does not need.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: the write failure.
func (f themeFiles) ReplaceTheme(_ context.Context, th *theme.Theme) (string, error) {
	return theme.ReplaceDir(f.dir, th) //nolint:wrapcheck // theme errors already say what failed.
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

// shortenHome puts ~/ in place of the user's home directory at the start of a path, as the
// Import theme dialog writes a path.
//
// Parameters:
//   - path: the path.
//
// Returns:
//   - string: the path, with ~/ in place of the home directory, or the path as it is when it
//     lies outside the home directory or the home directory is not known.
func shortenHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}

	rest, ok := strings.CutPrefix(path, home+string(filepath.Separator))
	if !ok {
		return path
	}

	return homePrefix + filepath.ToSlash(rest)
}

// loadThemes returns the themes to choose from: the built-in set and the ones the user
// imported. An imported theme that does not load is left out, and logged.
//
// Parameters:
//   - dir: the themes directory, which holds the imported themes.
//   - log: the logger for the themes that did not load.
//
// Returns:
//   - []*theme.Theme: the themes, the built-in ones first.
//   - error: the failure to load the built-in themes.
func loadThemes(dir string, log *zerolog.Logger) ([]*theme.Theme, error) {
	themes, err := theme.Builtin()
	if err != nil {
		return nil, fmt.Errorf("load themes: %w", err)
	}

	kept, err := theme.LoadDir(dir, themes)
	if err != nil {
		log.Warn().Err(err).Msg("some imported themes did not load")
	}

	return append(themes, kept...), nil
}
