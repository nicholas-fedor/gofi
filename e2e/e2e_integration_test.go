// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e"
	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// Timeouts of the screens the tests wait for.
const (
	// startTimeout covers the library scan and the first frame.
	startTimeout = 20 * time.Second
	// screenTimeout covers one frame after a key press.
	screenTimeout = 10 * time.Second
)

var (
	// binary is the gofi binary TestMain builds once for every test.
	binary string
	// passphrase locks the secrets file of the remote source tests. It is new on every run, so it
	// can match no other text in a sandbox and the leak scan finds only a real leak.
	passphrase = "e2e-secret-" + rand.Text()
)

// TestMain builds gofi with the null audio sink once and runs the tests. Then it removes the
// build.
func TestMain(m *testing.M) {
	os.Exit(run(m))
}

// run builds gofi and runs the tests.
func run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "gofi-e2e-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	defer func() { _ = os.RemoveAll(dir) }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	binary, err = harness.Build(ctx, dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	return m.Run()
}

// startLibrary starts gofi at a size with the default library and waits for its albums.
func startLibrary(t *testing.T, width, height int) *harness.TUI {
	t.Helper()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
		},
		Binary: binary, Passphrase: "", Args: nil, Env: nil, Width: width, Height: height, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	return tui
}

// containsAll returns a condition that holds when the screen shows every text.
func containsAll(texts ...string) func(screen []string) bool {
	return func(screen []string) bool {
		for _, text := range texts {
			if !terminal.Contains(screen, text) {
				return false
			}
		}

		return true
	}
}

// TestAlbumsPanel covers the first screen at 80x24: the Albums panel lists every seeded album,
// newest first, with its artist and year.
func TestAlbumsPanel(t *testing.T) {
	t.Parallel()

	tui := startLibrary(t, 80, 24)
	tui.WaitForFunc(t, "the seeded albums", containsAll("gofi › Albums", "Albums 3", "1–3 of 3"), screenTimeout)

	screen := tui.Screen()

	assert.Contains(t, screen[5], "Mezzanine")
	assert.Contains(t, screen[5], "Massive Attack")
	assert.Contains(t, screen[5], "1998")
	assert.Contains(t, screen[6], "Blue Lines")
	assert.Contains(t, screen[7], "Homogenic")
	assert.Contains(t, screen[7], "Björk")
	assert.Contains(t, screen[20], "Nothing playing")
}

// TestSearchLocal covers the Search view: / opens it from the Albums tab, and typing a query
// lists the matching album and tracks in the Local group.
func TestSearchLocal(t *testing.T) {
	t.Parallel()

	tui := startLibrary(t, 80, 24)

	tui.Press("/")
	tui.WaitFor(t, "gofi › Search", screenTimeout)
	tui.Type("mezz")
	tui.WaitForFunc(t, "the Local group",
		containsAll("/ mezz", "Local 4", "ALBUMS 1", "TRACKS 3", "Teardrop"), screenTimeout)

	tui.Press("esc", "esc")
	tui.WaitFor(t, "gofi › Albums", screenTimeout)
}

// TestTabs covers that the number keys open each tab of the compact layout.
func TestTabs(t *testing.T) {
	t.Parallel()

	tui := startLibrary(t, 80, 24)

	// tabs lists each tab key with the breadcrumb it shows.
	tabs := []struct {
		key   string
		title string
	}{
		{key: terminal.ViewArtists, title: "Artists"},
		{key: terminal.ViewTracks, title: "Tracks"},
		{key: terminal.ViewQueue, title: "Queue"},
		{key: terminal.ViewRadio, title: "Radio"},
		{key: terminal.ViewSources, title: "Sources"},
		{key: terminal.ViewAlbums, title: "Albums"},
	}

	for _, tab := range tabs {
		tui.Press(tab.key)
		tui.WaitFor(t, "gofi › "+tab.title, screenTimeout)
	}
}

// TestMiniPlayer covers playback through the null audio sink and the resize to the mini player:
//   - enter opens the album under the cursor, and enter again plays it from its first track.
//   - its position advances.
//   - at 37x12 the mini player shows the playing track with the rest of the album up next.
func TestMiniPlayer(t *testing.T) {
	t.Parallel()

	tui := startLibrary(t, 80, 24)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Angel playing", containsAll("Angel", "Next", "Risingson", "0:01"), screenTimeout)

	tui.Resize(37, 12)
	tui.WaitForFunc(t, "the mini player",
		containsAll("UP NEXT", "1 Risingson", "2 Teardrop", "Angel · Massive Attack"), screenTimeout)

	for _, row := range tui.Screen() {
		assert.LessOrEqual(t, len([]rune(row)), 37, "row %q fits the window", row)
	}

	tui.Resize(80, 24)
	tui.WaitFor(t, "gofi › Albums", screenTimeout)
}

// TestQuit covers that q quits cleanly, leaving the alternate screen with a zero exit status.
func TestQuit(t *testing.T) {
	t.Parallel()

	tui := startLibrary(t, 80, 24)

	tui.Press("q")
	tui.WaitExit(t, screenTimeout)

	assert.NotContains(t, tui.Text(), "gofi › Albums", "the TUI left the alternate screen")
}

// TestSubsonicSource covers a music server added headless:
//   - the search lists its matches beside the local ones.
//   - ] switches the Albums tab to it.
//   - the songs of the album opened there stream and play.
//   - the Now playing view names the playing song's format with the bitrate the server reports.
func TestSubsonicSource(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return err
			}

			return setup.AddSubsonic(ctx, sb, "Navidrome", server, passphrase)
		},
		Binary: binary, Passphrase: passphrase, Args: nil, Env: nil, Width: 80, Height: 24, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	tui.Press("/")
	tui.Type("massive")
	tui.WaitForFunc(t, "both groups", containsAll("2 of 2 sources", "Local 8", "Navidrome 1"), screenTimeout)

	tui.Press("esc", "esc", "]")
	tui.WaitForFunc(t, "the server's albums", containsAll("Navidrome ▾", "Geogaddi", "Heligoland"), screenTimeout)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Geogaddi", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "a streamed song playing", containsAll("Music Is Math", "Dawn Chorus", "0:01"), screenTimeout)

	tui.Snapshot("subsonic-playing")

	tui.Press("o")
	tui.WaitForFunc(t, "the song's format", containsAll("gofi › Now playing", "Format", "WAV · 64 kbps"), screenTimeout)
}

// TestDrive covers the driver commands as tuidrive runs them, the mouse commands among them:
//   - each prints the screen once it settles.
//   - a bad command prints its error, and the driver carries on.
//   - quit reports a clean exit.
func TestDrive(t *testing.T) {
	t.Parallel()

	snapshot := filepath.Join(t.TempDir(), "mini.txt")
	script := strings.Join([]string{
		"wait Mezzanine 20s", "# a comment", "", "keys /", "type mezz", "wait Local 4 5s", "keys esc esc",
		"resize 37 12", "wait UP NEXT", "cell 2 1", "click 0 0", "wheel down 5 3", "dclick 5 3", "wheel sideways 1 1",
		"wheel", "click 1", "bogus", "resize 37", "sleep 10ms", "screen",
		"snapshot " + snapshot, "log", "quit", "keys q",
	}, "\n")

	term, err := harness.Launch(t.Context(), &harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
		},
		Binary: binary, Passphrase: "", Args: nil, Env: nil, Width: 80, Height: 24, Keep: false,
	})
	require.NoError(t, err)

	var out bytes.Buffer

	require.NoError(t, e2e.Drive(t.Context(), term, strings.NewReader(script), &out))

	text := out.String()

	assert.Contains(t, text, "== start (80x24)")
	assert.Contains(t, text, "== type mezz (80x24)")
	assert.Contains(t, text, "Local 4")
	assert.Contains(t, text, "== resize 37 12 (37x12)")
	assert.Contains(t, text, `cell 2 1: "U" fg=#`)
	assert.Contains(t, text, "== click 0 0 (37x12)")
	assert.Contains(t, text, "== wheel down 5 3 (37x12)")
	assert.Contains(t, text, "== dclick 5 3 (37x12)")
	assert.Contains(t, text, `error: bad arguments: want up or down, got "sideways"`)
	assert.Contains(t, text, "error: bad arguments: want up or down and a cell")
	assert.Contains(t, text, `error: unknown command: "bogus"`)
	assert.Contains(t, text, "error: bad arguments")
	assert.Contains(t, text, `"message":"starting"`)
	assert.True(t, strings.HasSuffix(text, "== quit\nexit: clean\n"), "quit ends the script")
	assert.NotContains(t, text, "== keys q", "nothing runs after quit")

	saved, err := os.ReadFile(snapshot)
	require.NoError(t, err)
	assert.Contains(t, string(saved), "UP NEXT")
}

// TestCloseReportsExit covers that Close fails when gofi exits with an error, here because the
// root command takes no arguments.
func TestCloseReportsExit(t *testing.T) {
	t.Parallel()

	term, err := harness.Launch(t.Context(), &harness.Options{
		Setup: nil, Binary: binary, Passphrase: "", Args: []string{"no-such-command"}, Env: nil,
		Width: 80, Height: 24, Keep: false,
	})
	require.NoError(t, err)

	err = term.Close()
	require.ErrorIs(t, err, terminal.ErrExited)
	require.ErrorContains(t, err, "exit status 1")
	require.ErrorContains(t, err, "no-such-command")
}

// TestCellStyle covers the style queries: the selected album row is drawn in the theme's
// colors, which differ from the rows around it.
func TestCellStyle(t *testing.T) {
	t.Parallel()

	tui := startLibrary(t, 80, 24)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", screenTimeout)
	tui.Press("enter")
	tui.WaitFor(t, "0:01", screenTimeout)
	tui.Press("esc")
	tui.WaitFor(t, "▶ Mezzanine", screenTimeout)

	selected, ok := tui.Cell(3, 5)
	assert.True(t, ok)

	other, ok := tui.Cell(3, 6)
	assert.True(t, ok)

	assert.Equal(t, "M", selected.Text)
	assert.NotNil(t, selected.Fg, "the theme colors the selected row")
	assert.NotEqual(t, selected.Fg, other.Fg, "the selected row stands out")
	assert.True(t, strings.HasPrefix(tui.Screen()[5], "│▶ Mezzanine"))
}
