// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// newFinder returns what finds stations in radio-browser.info for the commands. It pairs the
// directory's client, which names gofi's version, with the file of the last search in the cache
// directory.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - directory.Finder: the finder.
//   - error: the directories cannot be resolved.
func newFinder(rootFlags *root.Flags) (directory.Finder, error) {
	resolved, err := dirs.Resolve(rootFlags.DataDir)
	if err != nil {
		return directory.Finder{}, fmt.Errorf("radio: %w", err)
	}

	return directory.Finder{
		Client: directory.NewDefault(build.UserAgent(), e2eenv.Read().RadioBrowser), Memory: resolved.RadioSearch(),
	}, nil
}
