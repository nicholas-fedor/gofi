// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"image/color"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
)

// ThemeFiles reads every theme file as imported, as the Import theme board's files answer.
//
// It records the paths it reads and the themes it keeps. It also records the themes the theme
// editor saves and the Settings view exports, and counts the loads of the themes directory.
type ThemeFiles struct {
	// ReadErr fails ReadTheme when set.
	ReadErr error
	// KeepErr fails KeepTheme when set.
	KeepErr error
	// SaveErr fails CreateTheme and ReplaceTheme when set.
	SaveErr error
	// ExportErr fails ExportTheme when set.
	ExportErr error
	// LoadErr is what every load of the themes directory returns.
	LoadErr error
	// Imported is what every read gives.
	Imported *importer.Imported
	// SavePath is the path every save gives.
	SavePath string
	// ExportPath is the path every export gives.
	ExportPath string
	// Reads are the paths read, in order.
	Reads []string
	// Kept are the themes kept, in order.
	Kept []*theme.Theme
	// Created are the themes saved as new, in order.
	Created []*theme.Theme
	// Replaced are the themes saved over their own files, in order.
	Replaced []*theme.Theme
	// Exported are the themes exported, in order.
	Exported []*theme.Theme
	// Loaded is what every load of the themes directory gives.
	Loaded []*theme.Theme
	// Loads is how many times the themes directory was loaded.
	Loads int
	// mu guards the records.
	mu sync.Mutex
}

// BoardThemeFile is the file named on the Import theme board.
const BoardThemeFile = "~/.config/ghostty/themes/rose-pine-moon"

// The contrast ratios the Import theme board's adjustments name, before and after.
const (
	// dimBefore is the ratio of the dim text before it is adjusted.
	dimBefore = 3.85
	// dimAfter is the ratio of the dim text after it is adjusted.
	dimAfter = 4.62
	// errorBefore is the ratio of the error color before it is adjusted.
	errorBefore = 4.12
	// errorAfter is the ratio of the error color after it is adjusted.
	errorAfter = 4.71
)

// NewThemeFiles returns theme files whose reads give imported.
//
// Parameters:
//   - imported: what every read gives, or nil.
//
// Returns:
//   - *ThemeFiles: the theme files.
func NewThemeFiles(imported *importer.Imported) *ThemeFiles {
	return &ThemeFiles{
		ReadErr: nil, KeepErr: nil, SaveErr: nil, ExportErr: nil, LoadErr: nil, Imported: imported, SavePath: "",
		ExportPath: "", Reads: nil, Kept: nil, Created: nil, Replaced: nil, Exported: nil, Loaded: nil, Loads: 0,
		mu: sync.Mutex{},
	}
}

// BuiltinThemes returns the built-in themes.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []*theme.Theme: the themes.
func BuiltinThemes(t *testing.T) []*theme.Theme {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	return themes
}

// ThemeImport returns the imported theme that the Import theme board shows. It is the dark theme
// Rosé Pine Moon from Ghostty, with its dim text and error adjusted for contrast.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *importer.Imported: the import.
func ThemeImport(t *testing.T) *importer.Imported {
	t.Helper()

	rose, err := theme.Resolve(BuiltinThemes(t), "rose-pine-moon", theme.Dark)
	require.NoError(t, err)

	return &importer.Imported{
		Original: rose, Adjusted: rose, Format: importer.FormatGhostty, Unmet: nil,
		Adjustments: []theme.Adjustment{
			{Token: theme.TextDim, Before: dimBefore, After: dimAfter, From: color.RGBA{}, To: color.RGBA{}},
			{Token: theme.Error, Before: errorBefore, After: errorAfter, From: color.RGBA{}, To: color.RGBA{}},
		},
	}
}

// CreateTheme records the theme and returns SavePath, or SaveErr.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - string: SavePath, or "".
//   - error: SaveErr.
func (f *ThemeFiles) CreateTheme(_ context.Context, th *theme.Theme) (string, error) {
	return f.save(&f.Created, th)
}

// ExportTheme records the theme and returns ExportPath, or ExportErr.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - string: ExportPath, or "".
//   - error: ExportErr.
func (f *ThemeFiles) ExportTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Exported = append(f.Exported, th)

	if f.ExportErr != nil {
		return "", f.ExportErr
	}

	return f.ExportPath, nil
}

// KeepTheme records the theme and returns KeepErr.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - error: KeepErr.
func (f *ThemeFiles) KeepTheme(_ context.Context, th *theme.Theme) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Kept = append(f.Kept, th)

	return f.KeepErr
}

// LoadThemes counts the load and returns Loaded, with LoadErr.
//
// Returns:
//   - []*theme.Theme: Loaded.
//   - error: LoadErr.
func (f *ThemeFiles) LoadThemes(context.Context) ([]*theme.Theme, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Loads++

	return f.Loaded, f.LoadErr
}

// ReadTheme records the path and returns Imported, or ReadErr.
//
// Parameters:
//   - path: the file's path.
//
// Returns:
//   - *importer.Imported: Imported, or nil.
//   - error: ReadErr.
func (f *ThemeFiles) ReadTheme(_ context.Context, path string, _ []*theme.Theme) (*importer.Imported, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Reads = append(f.Reads, path)

	if f.ReadErr != nil {
		return nil, f.ReadErr
	}

	return f.Imported, nil
}

// ReplaceTheme records the theme and returns SavePath, or SaveErr.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - string: SavePath, or "".
//   - error: SaveErr.
func (f *ThemeFiles) ReplaceTheme(_ context.Context, th *theme.Theme) (string, error) {
	return f.save(&f.Replaced, th)
}

// save records a theme the theme editor saved, and answers with SavePath or SaveErr.
//
// Parameters:
//   - saved: the themes saved the same way so far, which the theme is added to.
//   - th: the theme.
//
// Returns:
//   - string: SavePath, or "".
//   - error: SaveErr.
func (f *ThemeFiles) save(saved *[]*theme.Theme, th *theme.Theme) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	*saved = append(*saved, th)

	if f.SaveErr != nil {
		return "", f.SaveErr
	}

	return f.SavePath, nil
}
