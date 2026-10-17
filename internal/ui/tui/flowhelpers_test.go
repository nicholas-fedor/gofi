// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// fakeSetup is a library setup that records what it is asked and answers from memory.
type fakeSetup struct {
	// countErr fails CountFiles when set.
	countErr error
	// keepErr fails KeepFolders when set.
	keepErr error
	// stationErr fails AddStation when set.
	stationErr error
	// counted records the folders of each count, in order.
	counted [][]string
	// kept records the folders of each keep, in order.
	kept [][]string
	// stations records each station added, as name=url.
	stations []string
	// details records the details of each station added, in order.
	details []stations.Details
	// found is what CountFiles returns.
	found local.FileCount
	// scans counts the calls to Scan.
	scans int
	// mu guards the records.
	mu sync.Mutex
}

// Board values of the flow boards.
const (
	// boardFiles is how many audio files the first run board counts.
	boardFiles = 8412
)

// The fakes stand in for the admins.
var (
	_ subsonicdialog.Adder = (*designtest.Subsonic)(nil)
	_ LibrarySetup         = (*fakeSetup)(nil)
)

// errFake is a failure the fakes return.
var errFake = errors.New("fake failure")

// AddStation records the station and its details and returns stationErr.
//
// Parameters:
//   - name: the station name.
//   - rawURL: the stream address.
//   - details: what is known of the station.
//
// Returns:
//   - error: stationErr.
func (f *fakeSetup) AddStation(_ context.Context, name, rawURL string, details stations.Details) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stations = append(f.stations, name+"="+rawURL)
	f.details = append(f.details, details)

	return f.stationErr
}

// CountFiles records the folders and returns found, or countErr.
//
// Parameters:
//   - ctx: fails the count once canceled.
//   - folders: the folders.
//
// Returns:
//   - local.FileCount: found.
//   - error: countErr, or the cancellation of ctx.
func (f *fakeSetup) CountFiles(ctx context.Context, folders []string) (local.FileCount, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.counted = append(f.counted, folders)

	if ctx.Err() != nil {
		return local.FileCount{}, ctx.Err()
	}

	return f.found, f.countErr
}

// KeepFolders records the folders and returns keepErr.
//
// Parameters:
//   - folders: the folders.
//
// Returns:
//   - error: keepErr.
func (f *fakeSetup) KeepFolders(_ context.Context, folders []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.kept = append(f.kept, folders)

	return f.keepErr
}

// Scan counts the call.
//
// Returns:
//   - local.Result: no changes.
//   - error: nil.
func (f *fakeSetup) Scan(context.Context) (local.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.scans++

	return local.Result{}, nil
}

// newFakeSetup returns a setup whose counts find the first run board's files.
func newFakeSetup() *fakeSetup {
	return &fakeSetup{
		countErr: nil, keepErr: nil, stationErr: nil, counted: nil, kept: nil, stations: nil,
		found: local.FileCount{Missing: nil, Files: boardFiles}, scans: 0, mu: sync.Mutex{},
	}
}

// welcomeBoard returns the Welcome dialog the first run board shows: ~/Music counted at 8,412
// audio files, gofi's theme following the terminal, which is dark, and the folder in focus.
func welcomeBoard(t *testing.T) *welcomedialog.Dialog {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	w := welcomedialog.New(&welcomedialog.Deps{
		Parent: t.Context(), Count: newFakeSetup().CountFiles, Apply: func(string, string) {},
		Resolve: welcomeResolve(themeResolver{themes: themes, detected: theme.Dark}), Family: familyOf, Keep: nil,
		KeepTheme: nil, Dismiss: nil, Folder: "~/Music",
		Kept: welcomedialog.Pick{Name: fallbackTheme, Mode: appearanceAuto}, Appearances: welcomeAppearances(),
	})
	w.Land(w.Count()())

	return w
}

// firstRunState is the playback state the first run board shows: the history state with nothing
// queued and nothing playing, as on a first start.
func firstRunState() playback.State {
	st := designtest.HistoryState()

	st.Queue, st.Current, st.Position, st.Duration, st.Status = nil, 0, 0, 0, playback.StatusStopped

	return st
}

// boardSecret returns the board's password as a secret, for the tests that check where it went.
func boardSecret() secrets.Secret {
	return secrets.New(designtest.BoardPassword)
}

// drawnDialog draws a dialog over the rows above the player at 120x36, and returns what it shows.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - string: the text, one line per row.
func drawnDialog(t *testing.T, d dialog.Drawer) string {
	t.Helper()

	pal := designtest.Palette(t)
	area := dialogArea(120, 36)
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	return cv.Plain()
}

// typeName returns the name of a value's type, such as tea.setClipboardMsg, which tells apart
// the commands bubbletea keeps unexported.
func typeName(value any) string {
	return fmt.Sprintf("%T", value)
}
