// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keeper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// How the themes directory and its files are made.
const (
	// dirMode is the mode of the themes directory.
	dirMode = 0o700
	// fileMode is the mode of a kept theme.
	fileMode = 0o600
)

// ErrThemeTaken is returned for a kept theme whose ID a built-in theme or a family has, or whose
// file is there already.
var ErrThemeTaken = errors.New("theme ID is taken")

// LoadAll returns the themes to choose from, the built-in ones first and then the ones kept in dir.
//
// Each gofi TOML file in dir is a kept theme, whose ID is its file name. A kept file that does not
// parse is left out, and so is one whose ID a built-in theme or a family has. Its failure is
// returned with the themes for the caller to report.
//
// Parameters:
//   - dir: the themes directory.
//
// Returns:
//   - []*theme.Theme: the themes, the built-in ones first, or nil when the built-in ones do not load.
//   - error: the built-in themes' failure, the kept files' failures joined, or nil.
func LoadAll(dir string) ([]*theme.Theme, error) {
	builtin, err := theme.Builtin()
	if err != nil {
		return nil, err //nolint:wrapcheck // Builtin's errors say the read failed or wrap ErrInvalidTheme.
	}

	kept, err := loadDir(dir, builtin)

	return append(builtin, kept...), err
}

// loadDir reads the themes kept in dir.
//
// That is each gofi TOML file there, with its file name as its ID. A directory that is not there is
// read as an empty one. A file that does not parse is left out, and so is one whose ID a built-in
// theme or a family has, with its failure returned beside the themes read.
//
// Parameters:
//   - dir: the themes directory.
//   - builtin: the built-in themes, whose IDs the kept themes must not take.
//
// Returns:
//   - []*theme.Theme: the themes read, by file name.
//   - error: the failures, joined, or nil.
func loadDir(dir string, builtin []*theme.Theme) ([]*theme.Theme, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read themes: %w", err)
	}

	var (
		themes []*theme.Theme
		errs   []error
	)

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != theme.FileExt {
			continue
		}

		th, loadErr := loadKept(filepath.Join(dir, entry.Name()), builtin)
		if loadErr != nil {
			errs = append(errs, loadErr)

			continue
		}

		themes = append(themes, th)
	}

	return themes, errors.Join(errs...)
}

// SaveDir keeps a theme in dir, which it makes when it is not there, as gofi TOML in a file named
// by its ID that only the user can read.
//
// Parameters:
//   - dir: the themes directory.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: [ErrThemeTaken] for a file that is there already, or the write failure.
func SaveDir(dir string, th *theme.Theme) (string, error) {
	err := os.MkdirAll(dir, dirMode)
	if err != nil {
		return "", fmt.Errorf("keep theme: %w", err)
	}

	path := filepath.Join(dir, th.ID+theme.FileExt)

	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("keep theme %s: %w", th.ID, ErrThemeTaken)
	}

	if err != nil {
		return "", fmt.Errorf("keep theme: %w", err)
	}

	_, err = out.Write(th.Encode())

	return path, errors.Join(wrapKeep(err), wrapKeep(out.Close()))
}

// replaceDir keeps a theme in dir as gofi TOML in a file named by its ID, in place of a file there
// already.
//
// Only the user can read the file. The theme goes to a new file first, which then takes the old
// one's place, and a failed write leaves the old file as it was. The directory is made when it is
// not there.
//
// Parameters:
//   - dir: the themes directory.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: the write failure.
func replaceDir(dir string, th *theme.Theme) (string, error) {
	err := os.MkdirAll(dir, dirMode)
	if err != nil {
		return "", fmt.Errorf("keep theme: %w", err)
	}

	out, err := os.CreateTemp(dir, "."+th.ID+"-*"+theme.FileExt)
	if err != nil {
		return "", fmt.Errorf("keep theme: %w", err)
	}

	_, err = out.Write(th.Encode())

	err = errors.Join(wrapKeep(err), wrapKeep(out.Chmod(fileMode)), wrapKeep(out.Close()))
	if err != nil {
		_ = os.Remove(out.Name())

		return "", err
	}

	path := filepath.Join(dir, th.ID+theme.FileExt)

	err = os.Rename(out.Name(), path)
	if err != nil {
		_ = os.Remove(out.Name())

		return "", fmt.Errorf("keep theme %s: %w", th.ID, err)
	}

	return path, nil
}

// loadKept reads one kept theme.
//
// Parameters:
//   - path: the file.
//   - builtin: the built-in themes.
//
// Returns:
//   - *theme.Theme: the theme.
//   - error: [ErrThemeTaken], an error wrapping [theme.ErrInvalidTheme], or the read failure.
func loadKept(path string, builtin []*theme.Theme) (*theme.Theme, error) {
	id := strings.TrimSuffix(filepath.Base(path), theme.FileExt)

	taken := slices.ContainsFunc(builtin, func(th *theme.Theme) bool { return th.ID == id }) ||
		slices.ContainsFunc(theme.Families(), func(family theme.Family) bool { return family.ID == id })
	if taken {
		return nil, fmt.Errorf("load theme %s: %w", id, ErrThemeTaken)
	}

	data, err := theme.ReadCapped(path)
	if err != nil {
		return nil, err //nolint:wrapcheck // ReadCapped says the theme read failed.
	}

	return theme.Parse(id, data) //nolint:wrapcheck // Parse's errors wrap ErrInvalidTheme and say what is wrong.
}

// wrapKeep wraps a write failure, or returns nil.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: the wrapped failure, or nil.
func wrapKeep(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("keep theme: %w", err)
}
