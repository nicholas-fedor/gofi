// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Where imported themes are kept, and how large a file gofi reads.
const (
	// themeExt is the extension of a kept theme.
	themeExt = ".toml"
	// dirMode is the mode of the themes directory.
	dirMode = 0o700
	// fileMode is the mode of a kept theme.
	fileMode = 0o600
	// maxFileSize is the largest theme file gofi reads. Theme files are a few kilobytes.
	maxFileSize = 1 << 20
)

var (
	// ErrThemeTaken is returned for a kept theme whose ID a built-in theme or a family has, or
	// whose file is there already.
	ErrThemeTaken = errors.New("theme ID is taken")
	// ErrTooLarge is returned for a theme file larger than gofi reads.
	ErrTooLarge = errors.New("theme file is too large")
)

// LoadAll returns the themes to choose from: the built-in ones, then the ones kept in dir, as
// LoadDir reads them. A kept file that does not load is left out, and its failure returned with
// the themes, for the caller to report.
//
// Parameters:
//   - dir: the themes directory.
//
// Returns:
//   - []*Theme: the themes, the built-in ones first, or nil when the built-in ones do not load.
//   - error: the built-in themes' failure, the kept files' failures joined, or nil.
func LoadAll(dir string) ([]*Theme, error) {
	builtin, err := Builtin()
	if err != nil {
		return nil, err
	}

	kept, err := LoadDir(dir, builtin)

	return append(builtin, kept...), err
}

// LoadDir reads the themes kept in dir: each gofi TOML file there, whose ID is its file name.
// A directory that is not there holds none. A file that does not parse, or whose ID a built-in
// theme or a family has, is left out, and its failure returned with the themes read.
//
// Parameters:
//   - dir: the themes directory.
//   - builtin: the built-in themes, whose IDs the kept themes must not take.
//
// Returns:
//   - []*Theme: the themes read, by file name.
//   - error: the failures, joined, or nil.
func LoadDir(dir string, builtin []*Theme) ([]*Theme, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read themes: %w", err)
	}

	var (
		themes []*Theme
		errs   []error
	)

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != themeExt {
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

// ReadImport reads a theme file for import, as [Import] does.
//
// Parameters:
//   - path: the file.
//   - taken: the themes there are.
//
// Returns:
//   - *Imported: the theme, its adjusted copy and what changed.
//   - error: [ErrTooLarge], [ErrUnknownFormat], an error wrapping [ErrInvalidTheme], or the
//     read failure.
func ReadImport(path string, taken []*Theme) (*Imported, error) {
	data, err := readCapped(path)
	if err != nil {
		return nil, err
	}

	imported, err := Import(path, data, taken)
	if err != nil {
		return nil, fmt.Errorf("import %s: %w", filepath.Base(path), err)
	}

	return imported, nil
}

// SaveDir keeps a theme in dir as gofi TOML, in a file named by its ID, which only the user can
// read. The directory is made when it is not there.
//
// Parameters:
//   - dir: the themes directory.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: [ErrThemeTaken] for a file that is there already, or the write failure.
func SaveDir(dir string, th *Theme) (string, error) {
	err := os.MkdirAll(dir, dirMode)
	if err != nil {
		return "", fmt.Errorf("keep theme: %w", err)
	}

	path := filepath.Join(dir, th.ID+themeExt)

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

// ReplaceDir keeps a theme in dir as gofi TOML, in a file named by its ID, which only the user
// can read, in place of a file there already. The theme goes to a new file first, which then
// takes the old one's place, so a failed write leaves the old file as it was. The directory is
// made when it is not there.
//
// Parameters:
//   - dir: the themes directory.
//   - th: the theme.
//
// Returns:
//   - string: the file's path.
//   - error: the write failure.
func ReplaceDir(dir string, th *Theme) (string, error) {
	err := os.MkdirAll(dir, dirMode)
	if err != nil {
		return "", fmt.Errorf("keep theme: %w", err)
	}

	out, err := os.CreateTemp(dir, "."+th.ID+"-*"+themeExt)
	if err != nil {
		return "", fmt.Errorf("keep theme: %w", err)
	}

	_, err = out.Write(th.Encode())

	err = errors.Join(wrapKeep(err), wrapKeep(out.Chmod(fileMode)), wrapKeep(out.Close()))
	if err != nil {
		_ = os.Remove(out.Name())

		return "", err
	}

	path := filepath.Join(dir, th.ID+themeExt)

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
//   - *Theme: the theme.
//   - error: [ErrThemeTaken], an error wrapping [ErrInvalidTheme], or the read failure.
func loadKept(path string, builtin []*Theme) (*Theme, error) {
	id := strings.TrimSuffix(filepath.Base(path), themeExt)

	taken := slices.ContainsFunc(builtin, func(th *Theme) bool { return th.ID == id }) ||
		slices.ContainsFunc(Families(), func(family Family) bool { return family.ID == id })
	if taken {
		return nil, fmt.Errorf("load theme %s: %w", id, ErrThemeTaken)
	}

	data, err := readCapped(path)
	if err != nil {
		return nil, err
	}

	return Parse(id, data)
}

// readCapped reads a file of at most maxFileSize bytes.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - []byte: the file.
//   - error: [ErrTooLarge], or the read failure.
func readCapped(path string) ([]byte, error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read theme: %w", err)
	}

	defer func() { _ = in.Close() }()

	data, err := io.ReadAll(io.LimitReader(in, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("read theme: %w", err)
	}

	if len(data) > maxFileSize {
		return nil, fmt.Errorf("read theme %s: %w", filepath.Base(path), ErrTooLarge)
	}

	return data, nil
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
