// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"image/color"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// ThemeKeeper reads every theme file as imported and records the paths it reads and the themes
// it keeps, as the Import theme board's files answer.
type ThemeKeeper struct {
	// ReadErr fails ReadTheme when set.
	ReadErr error
	// KeepErr fails KeepTheme when set.
	KeepErr error
	// Imported is what every read gives.
	Imported *theme.Imported
	// Reads are the paths read, in order.
	Reads []string
	// Kept are the themes kept, in order.
	Kept []*theme.Theme
	// mu guards Reads and Kept.
	mu sync.Mutex
}

// BoardThemeFile is the file the Import theme board names.
const BoardThemeFile = "~/.config/ghostty/themes/rose-pine-moon"

// The contrast ratios the Import theme board's adjustments name, before and after.
const (
	// dimBefore is the ratio of the dim text before its adjustment.
	dimBefore = 3.85
	// dimAfter is the ratio of the dim text after its adjustment.
	dimAfter = 4.62
	// errorBefore is the ratio of the error color before its adjustment.
	errorBefore = 4.12
	// errorAfter is the ratio of the error color after its adjustment.
	errorAfter = 4.71
)

// NewThemeKeeper returns a keeper whose reads give imported.
//
// Parameters:
//   - imported: what every read gives, or nil.
//
// Returns:
//   - *ThemeKeeper: the keeper.
func NewThemeKeeper(imported *theme.Imported) *ThemeKeeper {
	return &ThemeKeeper{ReadErr: nil, KeepErr: nil, Imported: imported, Reads: nil, Kept: nil, mu: sync.Mutex{}}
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

// ThemeImport returns the import the Import theme board shows: Rosé Pine Moon from Ghostty,
// dark, with its dim text and error adjusted for contrast.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *theme.Imported: the import.
func ThemeImport(t *testing.T) *theme.Imported {
	t.Helper()

	rose, err := theme.Resolve(BuiltinThemes(t), "rose-pine-moon", theme.Dark)
	require.NoError(t, err)

	return &theme.Imported{
		Original: rose, Adjusted: rose, Format: theme.FormatGhostty, Unmet: nil,
		Adjustments: []theme.Adjustment{
			{Token: theme.TextDim, Before: dimBefore, After: dimAfter, From: color.RGBA{}, To: color.RGBA{}},
			{Token: theme.Error, Before: errorBefore, After: errorAfter, From: color.RGBA{}, To: color.RGBA{}},
		},
	}
}

// KeepTheme records the theme and returns KeepErr.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - error: KeepErr.
func (f *ThemeKeeper) KeepTheme(_ context.Context, th *theme.Theme) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Kept = append(f.Kept, th)

	return f.KeepErr
}

// ReadTheme records the path and returns Imported, or ReadErr.
//
// Parameters:
//   - path: the file's path.
//
// Returns:
//   - *theme.Imported: Imported, or nil.
//   - error: ReadErr.
func (f *ThemeKeeper) ReadTheme(_ context.Context, path string, _ []*theme.Theme) (*theme.Imported, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Reads = append(f.Reads, path)

	if f.ReadErr != nil {
		return nil, f.ReadErr
	}

	return f.Imported, nil
}
