// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// withStations runs fn with the stations of a data directory: the running gofi's while one
// runs, or a session's of the command's own otherwise.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withStations(
	ctx context.Context, dataDir string, fn func(ctx context.Context, svc stations.Service) error,
) error {
	return owner.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(client *ipc.Client) stations.Service { return stations.Remote{Client: client} },
		func(_ context.Context, sess *session.Session) stations.Service {
			return stations.NewLibrary(sess.Store)
		},
		fn,
	)
}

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
		Client: directory.NewDefault(e2eenv.Read().RadioBrowser), Memory: resolved.RadioSearch(),
	}, nil
}
