// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// fakeAdder is a server adder that records what it is asked and answers from memory. It keeps
// the passwords it is given so tests can check where they went.
type fakeAdder struct {
	// testErr fails TestSubsonic when set.
	testErr error
	// addErr fails AddSubsonic when set.
	addErr error
	// conn is what AddSubsonic returns.
	conn accounts.Connection
	// login is what TestSubsonic and AddSubsonic return.
	login subsonic.Login
	// forms records each form asked about, in order.
	forms []subsonicForm
	// mu guards forms.
	mu sync.Mutex
}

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
	// boardPassword is the password the Add Navidrome / Subsonic board masks: twelve characters.
	boardPassword = "hunter2hunte"
)

// The fakes stand in for the admins.
var (
	_ ServerAdder  = (*fakeAdder)(nil)
	_ LibrarySetup = (*fakeSetup)(nil)
)

// errFake is a failure the fakes return.
var errFake = errors.New("fake failure")

// AddSubsonic records the form and returns conn and login, or addErr.
//
// Parameters:
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: conn.
//   - subsonic.Login: login.
//   - error: addErr.
func (f *fakeAdder) AddSubsonic(
	_ context.Context, rawURL, user string, password secrets.Secret,
) (accounts.Connection, subsonic.Login, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.forms = append(f.forms, subsonicForm{url: rawURL, user: user, password: password})

	return f.conn, f.login, f.addErr
}

// RelinkSubsonic records the form and returns conn, or addErr.
//
// Parameters:
//   - key: the server's key, recorded as the form's user.
//   - rawURL: the server address.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: conn.
//   - error: addErr.
func (f *fakeAdder) RelinkSubsonic(
	_ context.Context, key, rawURL, _ string, password secrets.Secret,
) (accounts.Connection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.forms = append(f.forms, subsonicForm{url: rawURL, user: key, password: password})

	return f.conn, f.addErr
}

// TestSubsonic records the form and returns login, or testErr.
//
// Parameters:
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - subsonic.Login: login.
//   - error: testErr.
func (f *fakeAdder) TestSubsonic(
	_ context.Context, rawURL, user string, password secrets.Secret,
) (subsonic.Login, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.forms = append(f.forms, subsonicForm{url: rawURL, user: user, password: password})

	return f.login, f.testErr
}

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

// newFakeAdder returns an adder whose logins report Navidrome 0.58 with 2,104 albums, as the
// Add Navidrome / Subsonic board shows.
func newFakeAdder() *fakeAdder {
	return &fakeAdder{
		testErr: nil, addErr: nil, conn: accounts.Connection{Server: nil, Err: nil},
		login: subsonic.Login{
			Software: subsonic.Software{Type: "navidrome", Version: "0.58", API: "1.16.1", OpenSubsonic: true},
			Albums:   menuServerCount,
		},
		forms: nil, mu: sync.Mutex{},
	}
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
func welcomeBoard(t *testing.T) *welcomeState {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	w := newWelcome(&welcomeDeps{
		parent: t.Context(), setup: newFakeSetup(), store: nil, apply: func(string, string) {}, run: testRun(t),
		folder: "~/Music", kept: themePick{name: fallbackTheme, mode: appearanceAuto}, themes: themes,
		detected: theme.Dark,
	})
	w.count = folderCount{files: boardFiles, state: countDone}

	return w
}

// subsonicBoard returns the Add Navidrome / Subsonic dialog its board shows: the server's
// address and user filled in, the twelve characters of the password typed with the focus on
// it, and a test that connected to Navidrome 0.58 with 2,104 albums.
func subsonicBoard(t *testing.T) *subsonicDialog {
	t.Helper()

	adder := newFakeAdder()
	d := newSubsonicDialog(adder, testRun(t))

	d.url = form.NewInput("https://music.home.lan")
	d.user = form.NewInput("nick")
	d.password.Insert(boardPassword)
	d.focus.At = subsonicPasswordControl
	d.status = loginStatus(nil, &adder.login)

	return d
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
	return secrets.New(boardPassword)
}

// warningRow draws a dialog of width over the rows above the player at 120x36, and returns the
// row under its Server URL field and the style of the row's first cell inside the dialog.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - width: the dialog's width.
//
// Returns:
//   - string: the row's text inside the dialog, trimmed.
//   - canvas.Style: the style of its first cell.
func warningRow(t *testing.T, d dialog.Drawer, width int) (string, canvas.Style) {
	t.Helper()

	pal := designtest.Palette(t)
	area := dialogArea(120, 36)
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	// Both dialogs are as tall as a form of three fields.
	col := (area.Width-width)/layout.Halves + dialog.Inset
	row := (area.Height-form.Height(subsonicFields))/layout.Halves + form.Top + 2
	line := []rune(strings.Split(cv.Plain(), "\n")[row])

	return strings.TrimSpace(string(line[col : col+width-dialog.Insets])), cv.StyleAt(col, row)
}
