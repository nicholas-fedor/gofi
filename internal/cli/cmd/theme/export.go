// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// exportMode is the mode of an exported theme file.
const exportMode = 0o600

// errUnknownTheme is returned for a theme name that no theme has.
var errUnknownTheme = errors.New("no theme has that name (gofi config get ui.theme names the one in use)")

// exportTheme writes a theme as gofi TOML to path, which only the user can read. When path is
// empty, it writes to out. A family's name exports its dark theme.
//
// Parameters:
//   - out: where the theme goes when path is empty.
//   - errOut: where kept themes that do not load are reported.
//   - themesDir: the themes directory.
//   - name: the theme's ID, or a family's.
//   - path: the file to write, or "".
//
// Returns:
//   - error: a refusal of a name no theme has, or the write failure.
func exportTheme(out, errOut io.Writer, themesDir, name, path string) error {
	themes, err := loadThemes(errOut, themesDir)
	if err != nil {
		return err
	}

	chosen, err := theme.Resolve(themes, name, theme.Dark)
	if err != nil {
		return fmt.Errorf("export %s: %w", name, errUnknownTheme)
	}

	if path == "" {
		_, err = out.Write(chosen.Encode())
		if err != nil {
			return fmt.Errorf("write theme: %w", err)
		}

		return nil
	}

	err = os.WriteFile(path, chosen.Encode(), exportMode)
	if err != nil {
		return fmt.Errorf("export %s: %w", name, err)
	}

	return nil
}
