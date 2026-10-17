// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"path/filepath"
	"strings"

	"github.com/adrg/xdg"
)

// HomePath writes a path in the home directory with a tilde, as the TUI shows folders.
//
// Parameters:
//   - path: the absolute path.
//
// Returns:
//   - string: the path with the home directory replaced by ~, or the path as it is.
func HomePath(path string) string {
	home := xdg.Home

	switch {
	case home == "":
		return path
	case path == home:
		return "~"
	case strings.HasPrefix(path, home+string(filepath.Separator)):
		return "~" + path[len(home):]
	default:
		return path
	}
}
