// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// fakeThemeKeeper reads every file as imported and records the themes kept, saved and exported.
type fakeThemeKeeper struct {
	// readErr is what every read returns.
	readErr error
	// saveErr is what every save of the theme editor returns.
	saveErr error
	// keepErr is what every keep returns.
	keepErr error
	// exportErr is what every export returns.
	exportErr error
	// loadErr is what every load of the themes directory returns.
	loadErr error
	// imported is what every read gives.
	imported *theme.Imported
	// exportPath is the path every export gives.
	exportPath string
	// savePath is the path every save of the theme editor gives.
	savePath string
	// created are the themes the theme editor saved as new.
	created []*theme.Theme
	// replaced are the themes the theme editor saved over their own files.
	replaced []*theme.Theme
	// reads are the paths read.
	reads []string
	// kept are the themes kept.
	kept []*theme.Theme
	// exported are the themes exported.
	exported []*theme.Theme
	// loaded is what every load of the themes directory gives.
	loaded []*theme.Theme
	// loads is how many times the themes directory was loaded.
	loads int
}

// CreateTheme records the theme and returns savePath, or saveErr.
func (f *fakeThemeKeeper) CreateTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.created = append(f.created, th)

	if f.saveErr != nil {
		return "", f.saveErr
	}

	return f.savePath, nil
}

// ReplaceTheme records the theme and returns savePath, or saveErr.
func (f *fakeThemeKeeper) ReplaceTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.replaced = append(f.replaced, th)

	if f.saveErr != nil {
		return "", f.saveErr
	}

	return f.savePath, nil
}

// ExportTheme records the theme and returns exportPath, or exportErr.
func (f *fakeThemeKeeper) ExportTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.exported = append(f.exported, th)

	if f.exportErr != nil {
		return "", f.exportErr
	}

	return f.exportPath, nil
}

// KeepTheme records the theme and returns keepErr.
func (f *fakeThemeKeeper) KeepTheme(_ context.Context, th *theme.Theme) error {
	f.kept = append(f.kept, th)

	return f.keepErr
}

// LoadThemes counts the load and returns loaded, with loadErr.
func (f *fakeThemeKeeper) LoadThemes(context.Context) ([]*theme.Theme, error) {
	f.loads++

	return f.loaded, f.loadErr
}

// ReadTheme records the path and returns imported, or readErr.
func (f *fakeThemeKeeper) ReadTheme(_ context.Context, path string, _ []*theme.Theme) (*theme.Imported, error) {
	f.reads = append(f.reads, path)

	if f.readErr != nil {
		return nil, f.readErr
	}

	return f.imported, nil
}

// TestThemeFiles covers reading a theme file named from the home directory, keeping the theme it
// imports in the themes directory under an ASCII ID, reading the directory back, keeping it twice
// refused, and a file that is not there.
func TestThemeFiles(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	dir := filepath.Join(home, "theme-files-test")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	themes := designtest.BuiltinThemes(t)
	rose, err := theme.Resolve(themes, "rose-pine-moon", theme.Dark)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "mine.toml"), rose.Encode(), 0o600))

	files := themeFiles{dir: filepath.Join(t.TempDir(), "themes")}

	imported, err := files.ReadTheme(t.Context(), "~/theme-files-test/mine.toml", themes)
	require.NoError(t, err)
	assert.Equal(t, theme.FormatGofi, imported.Format)
	assert.Equal(t, "rose-pine-moon-2", imported.Original.ID, "the built-in theme has its ID")
	assert.Equal(t, "Rosé Pine Moon 2", imported.Original.Name)

	none, err := files.LoadThemes(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none, "the themes directory is not there yet")

	require.NoError(t, files.KeepTheme(t.Context(), imported.Adjusted))
	require.ErrorIs(t, files.KeepTheme(t.Context(), imported.Adjusted), theme.ErrThemeTaken)

	kept, err := files.LoadThemes(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "rose-pine-moon-2", kept[0].ID, "the kept theme reads back under its ID")

	_, err = files.ReadTheme(t.Context(), filepath.Join(dir, "missing.toml"), themes)
	require.ErrorIs(t, err, os.ErrNotExist)

	path, err := expandHome("/abs/path")
	require.NoError(t, err)
	assert.Equal(t, "/abs/path", path)
}

// TestThemeFilesSave covers the theme editor's saves: a new theme kept in a new file named by its
// ID, a second new theme of that ID refused, and a change written over the file.
func TestThemeFilesSave(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "themes")
	files := themeFiles{dir: dir}
	th := designtest.UserTheme(t)

	path, err := files.CreateTheme(t.Context(), th)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "dusk.toml"), path)

	_, err = files.CreateTheme(t.Context(), th)
	require.ErrorIs(t, err, theme.ErrThemeTaken)

	changed := newBoardEditor(t, "gofi-dark").Draft()
	changed.ID, changed.Name = "dusk", "Dusk"

	path, err = files.ReplaceTheme(t.Context(), changed)
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, changed.Encode(), data)
}

// TestThemeFilesExport covers exporting a built-in theme as gofi TOML into the themes
// directory's exported folder, which only the user can open and read, writing it again over
// the first export, and the themes directory still loading without a failure afterwards, since
// gofi does not read the exported folder as kept themes. A folder that cannot be made fails.
func TestThemeFilesExport(t *testing.T) {
	t.Parallel()

	themes := designtest.BuiltinThemes(t)
	mocha, err := theme.Resolve(themes, "catppuccin-mocha", theme.Dark)
	require.NoError(t, err)

	files := themeFiles{dir: filepath.Join(t.TempDir(), "themes")}

	path, err := files.ExportTheme(t.Context(), mocha)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(files.dir, "exported", "catppuccin-mocha.toml"), path)

	_, err = files.ExportTheme(t.Context(), mocha)
	require.NoError(t, err, "a theme exported before is written again")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, mocha.Encode(), data)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	folder, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), folder.Mode().Perm())

	parsed, err := theme.Parse(mocha.ID, data)
	require.NoError(t, err)
	assert.Equal(t, mocha.Name, parsed.Name)

	kept, err := theme.LoadDir(files.dir, themes)
	require.NoError(t, err, "the exported folder holds no kept themes")
	assert.Empty(t, kept)

	blocked := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))

	_, err = themeFiles{dir: blocked}.ExportTheme(t.Context(), mocha)
	require.Error(t, err)
}

// TestShortenHome covers a path in the home directory shown from ~/, and paths outside it, such
// as one whose start only looks like the home directory's, shown as they are.
func TestShortenHome(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	tests := map[string]string{
		filepath.Join(home, ".config", "gofi", "themes", "exported", "nord.toml"): "~/.config/gofi/themes/exported/nord.toml",
		home + "-other/nord.toml": home + "-other/nord.toml",
		"/elsewhere/nord.toml":    "/elsewhere/nord.toml",
	}

	for path, want := range tests {
		t.Run(want, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, shortenHome(path))
		})
	}
}

// TestLoadThemes covers the themes to choose from: the built-in set first, then the ones the
// themes directory keeps, and a file that is no theme left out and logged.
func TestLoadThemes(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "broken.toml"), []byte("not = [a theme"), 0o600))

	var logs bytes.Buffer

	log := zerolog.New(&logs)

	themes, err := loadThemes(dir, &log)
	require.NoError(t, err)
	assert.Len(t, themes, len(builtin))
	assert.Contains(t, logs.String(), "some imported themes did not load")

	logs.Reset()

	themes, err = loadThemes(filepath.Join(dir, "none"), &log)
	require.NoError(t, err)
	assert.Equal(t, builtin[0].ID, themes[0].ID)
}
