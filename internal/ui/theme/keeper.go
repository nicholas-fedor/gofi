// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Keeper keeps the themes of a themes directory. It keeps the ones the user imports and the ones
// the theme editor saves, each in a gofi TOML file named by its ID. It also keeps the exported
// themes in the directory's exported folder.
type Keeper struct {
	// dir is the themes directory.
	dir string
}

// Where exported themes go.
const (
	// homePrefix starts a path in the user's home directory, as a shell writes it.
	homePrefix = "~/"
	// exportDir is the folder of the themes directory that exported themes go to. gofi reads
	// only the files of the themes directory itself as kept themes, so an exported built-in
	// theme never collides there with the built-in theme of its ID.
	exportDir = "exported"
	// exportDirMode is the mode of the exported folder, which only the user can open.
	exportDirMode = 0o700
)

// NewKeeper returns the keeper of the themes directory dir.
//
// Parameters:
//   - dir: the themes directory, which need not be there yet.
//
// Returns:
//   - Keeper: the keeper.
func NewKeeper(dir string) Keeper {
	return Keeper{dir: dir}
}

// CreateTheme keeps th in the themes directory as gofi TOML, in a new file named by its ID.
//
// Parameters:
//   - _: the context, which writing the file does not need.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: [ErrThemeTaken] for a file that is there already, or the write failure.
func (k Keeper) CreateTheme(_ context.Context, th *Theme) (string, error) {
	return SaveDir(k.dir, th)
}

// ExportTheme writes th as gofi TOML to the themes directory's exported folder, as gofi theme
// export writes it. The file is named by the theme's ID, and only the user can read it. The
// folder is made when it is not there, and a theme exported before is written again.
//
// Parameters:
//   - _: the context, which writing the file does not need.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: the write failure.
func (k Keeper) ExportTheme(_ context.Context, th *Theme) (string, error) {
	dir := filepath.Join(k.dir, exportDir)

	err := os.MkdirAll(dir, exportDirMode)
	if err != nil {
		return "", fmt.Errorf("export theme: %w", err)
	}

	path := filepath.Join(dir, th.ID+themeExt)

	err = os.WriteFile(path, th.Encode(), fileMode)
	if err != nil {
		return "", fmt.Errorf("export theme %s: %w", th.ID, err)
	}

	return path, nil
}

// KeepTheme keeps th in the themes directory as gofi TOML.
//
// Parameters:
//   - _: the context, which writing the file does not need.
//   - th: the theme.
//
// Returns:
//   - error: [ErrThemeTaken], or the write failure.
func (k Keeper) KeepTheme(_ context.Context, th *Theme) error {
	_, err := SaveDir(k.dir, th)

	return err
}

// LoadThemes reads the themes kept in the themes directory, as gofi reads them at start. A file
// that does not load is left out, and so is one whose ID a built-in theme has. Its failure is
// returned with the themes read.
//
// Parameters:
//   - _: the context, which reading the directory does not need.
//
// Returns:
//   - []*Theme: the themes read, by file name.
//   - error: the failures, joined, or the built-in themes' failure.
func (k Keeper) LoadThemes(_ context.Context) ([]*Theme, error) {
	builtin, err := Builtin()
	if err != nil {
		return nil, err
	}

	return LoadDir(k.dir, builtin)
}

// ReadTheme reads a theme file for import, with an ID and a name no theme of taken has. A path
// that starts with ~/ is in the user's home directory.
//
// Parameters:
//   - _: the context, which reading the file does not need.
//   - path: the file.
//   - taken: the themes there are.
//
// Returns:
//   - *Imported: the theme, its adjusted copy and what changed.
//   - error: [ErrUnknownFormat], an error wrapping [ErrInvalidTheme], or the read failure.
func (k Keeper) ReadTheme(_ context.Context, path string, taken []*Theme) (*Imported, error) {
	expanded, err := expandHome(path)
	if err != nil {
		return nil, err
	}

	return ReadImport(expanded, taken)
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
func (k Keeper) ReplaceTheme(_ context.Context, th *Theme) (string, error) {
	return ReplaceDir(k.dir, th)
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
