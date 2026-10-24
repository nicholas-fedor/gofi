// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// themesDir resolves the themes directory.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - string: the directory.
//   - error: the failure to resolve gofi's directories.
func themesDir(rootFlags *root.Flags) (string, error) {
	resolved, err := dirs.Resolve(rootFlags.DataDir)
	if err != nil {
		return "", fmt.Errorf("theme: %w", err)
	}

	return resolved.Themes(), nil
}

// loadThemes returns the built-in themes and the kept ones, reporting kept files that do not
// load.
//
// Parameters:
//   - errOut: where the failures are reported.
//   - themesDir: the themes directory.
//
// Returns:
//   - []*theme.Theme: the themes.
//   - error: the built-in themes' failure, or the report's.
func loadThemes(errOut io.Writer, themesDir string) ([]*theme.Theme, error) {
	builtin, err := theme.Builtin()
	if err != nil {
		return nil, err //nolint:wrapcheck // theme errors already say what failed.
	}

	kept, err := theme.LoadDir(themesDir, builtin)
	if err != nil {
		writeErr := output.Line(errOut, "gofi: some kept themes did not load: %v\n", err)
		if writeErr != nil {
			return nil, fmt.Errorf("report themes: %w", writeErr)
		}
	}

	return append(builtin, kept...), nil
}
