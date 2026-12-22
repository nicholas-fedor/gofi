// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package signin_test

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// Prompts gofi asks on the terminal for the secrets file.
const (
	// newPassphrasePrompt asks for a new file's passphrase.
	newPassphrasePrompt = "New passphrase:"
	// repeatPassphrasePrompt asks for it again.
	repeatPassphrasePrompt = "Repeat passphrase:"
	// passphrasePrompt asks for the passphrase of the file there is.
	passphrasePrompt = "Secrets passphrase:"
)

// startFirstRun starts gofi with env set on the first run over the default library, once setup has
// run.
//
// Parameters:
//   - t: the test.
//   - env: the environment variables gofi runs with.
//   - seed: prepares the sandbox further, or nil.
//
// Returns:
//   - *harness.TUI: gofi, which shows the Welcome dialog with its buttons.
func startFirstRun(t *testing.T, env []string, seed func(ctx context.Context, sb *harness.Sandbox) error) *harness.TUI {
	t.Helper()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := fixture.WriteLibrary(sb.Music, fixture.DefaultLibrary())
			if err != nil || seed == nil {
				return err
			}

			return seed(ctx, sb)
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: env, Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	// The tests wait for the buttons they click as well as the dialog's title, since the buttons
	// draw below it.
	tui.WaitForFunc(t, "the Welcome dialog", suite.ContainsAll("╭─ Welcome to gofi ─", "+ Jellyfin", "+ Plex",
		"Start ▸"), suite.StartTimeout)

	return tui
}

// TestFirstRunNoKeyring covers the first run's Plex and Jellyfin buttons with no keyring to keep a
// token in. The sandbox has none, since its session bus is not there. The test covers:
//   - each button opens the No keyring available dialog in place of its sign-in.
//   - Skip for now opens nothing.
//   - esc leaves the first run as it was.
//
// No sign-in starts, so neither plex.tv, which is pointed at an address that answers nothing, nor
// the fake Jellyfin hears anything.
func TestFirstRunNoKeyring(t *testing.T) {
	t.Parallel()

	server := jellyfintest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := startFirstRun(t, []string{e2eenv.PlexTVEnv + "=http://127.0.0.1:1"}, nil)

	tui.ClickText("+ Plex")
	tui.WaitForFunc(t, "the No keyring available dialog", suite.ContainsAll("╭─ No keyring available ─",
		"× No Secret Service on this session.", "● Encrypted file", "○ Skip for now", "gofi doctor", "Continue"),
		suite.ScreenTimeout)
	tui.Snapshot("no-keyring")

	tui.ClickText("Skip for now")
	tui.ClickText("Continue")
	tui.WaitForFunc(t, "the Welcome dialog again", func(screen []string) bool {
		return terminal.Contains(screen, "Welcome to gofi") && !terminal.Contains(screen, "No keyring available") &&
			terminal.Contains(screen, "+ Jellyfin")
	}, suite.ScreenTimeout)
	assert.NotContains(t, tui.Term().Text(), "Link Plex")

	tui.ClickText("+ Jellyfin")
	tui.WaitFor(t, "╭─ No keyring available ─", suite.ScreenTimeout)
	tui.Press("esc")
	tui.WaitForFunc(t, "the Welcome dialog again", func(screen []string) bool {
		return terminal.Contains(screen, "Welcome to gofi") && !terminal.Contains(screen, "No keyring available")
	}, suite.ScreenTimeout)
	assert.NotContains(t, tui.Term().Text(), "Add Jellyfin")
	assert.Empty(t, server.Token(), "no sign-in reached the server")
}

// TestFirstRunKeepsFile covers adding the first server from the first run with no keyring:
//   - the No keyring available dialog keeps credentials in a new encrypted file. gofi asks for
//     the file's passphrase twice on the terminal it hands over.
//   - then the Add Jellyfin dialog opens and signs in through Quick Connect.
//   - the server joins the sources connected, with its token in the file, which only its owner can
//     read.
//   - the screen and the log are free of the passphrase and the token.
func TestFirstRunKeepsFile(t *testing.T) {
	t.Parallel()

	server := jellyfintest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := startFirstRun(t, nil, nil)

	tui.ClickText("+ Jellyfin")
	tui.WaitForFunc(t, "the No keyring available dialog", suite.ContainsAll("╭─ No keyring available ─", "Continue"),
		suite.ScreenTimeout)
	tui.ClickText("Continue")
	tui.Answer(t, newPassphrasePrompt, suite.Passphrase)
	tui.Answer(t, repeatPassphrasePrompt, suite.Passphrase)

	tui.WaitFor(t, "╭─ Add Jellyfin ─", suite.ScreenTimeout)
	tui.Type(server.URL())
	tui.Press("enter")
	tui.WaitForFunc(t, "the Quick Connect code", suite.ContainsAll("3 1 4 1 5 9", "Waiting for approval in Jellyfin"),
		suite.ScreenTimeout)

	server.Approve()
	tui.WaitForFunc(t, "the Welcome dialog with the server", func(screen []string) bool {
		return terminal.Contains(screen, "Welcome to gofi") && !terminal.Contains(screen, "Add Jellyfin") &&
			!terminal.Contains(screen, "none yet") && terminal.Contains(screen, "Start ▸")
	}, suite.ScreenTimeout)

	tui.ClickText("Start ▸")
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)
	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the server's card", suite.ContainsAll("╭─ Jellyfin ─ Jellyfin", "● connected",
		"Credentials encrypted file"), suite.ScreenTimeout)
	tui.Snapshot("first-run-jellyfin-file")

	info, err := os.Stat(filepath.Join(tui.Term().Sandbox().Data, "secrets.age"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	log := tui.Term().Sandbox().Log()
	for _, secret := range []string{suite.Passphrase, server.Token(), server.Secret} {
		assert.NotContains(t, log, secret, "no credential reaches the log")
		assert.NotContains(t, tui.Term().Output(), secret, "no credential reaches the screen")
	}
}

// TestFirstRunUnlocksFile covers linking the first server from the first run with credentials
// already kept in an encrypted file.
//
// gofi asks for the file's passphrase on the terminal it hands over. The Link Plex dialog then
// shows its code, and once the fake plex.tv approves it, the server joins the sources connected.
// The passphrase never shows on the screen or in the log.
func TestFirstRunUnlocksFile(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	fake.Hold(math.MaxInt)

	tui := startFirstRun(t, []string{e2eenv.PlexTVEnv + "=" + fake.URL()}, func(ctx context.Context, sb *harness.Sandbox) error {
		return sb.InitSecrets(ctx, suite.Passphrase)
	})

	tui.ClickText("+ Plex")
	tui.Answer(t, passphrasePrompt, suite.Passphrase)
	tui.WaitForFunc(t, "the Link Plex dialog", suite.ContainsAll("╭─ Link Plex ─", "K 7 Q 4"), suite.ScreenTimeout)

	fake.Hold(0)
	tui.WaitForFunc(t, "the Welcome dialog with the server", func(screen []string) bool {
		return terminal.Contains(screen, "Welcome to gofi") && !terminal.Contains(screen, "Link Plex") &&
			!terminal.Contains(screen, "none yet") && terminal.Contains(screen, "Start ▸")
	}, suite.ScreenTimeout)

	tui.ClickText("Start ▸")
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)
	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the server's card", suite.ContainsAll("╭─ Plex ─ Plex", "● connected", "Credentials encrypted file"),
		suite.ScreenTimeout)

	assert.NotContains(t, tui.Term().Sandbox().Log(), suite.Passphrase)
	assert.NotContains(t, tui.Term().Output(), suite.Passphrase)
}

// TestDatabaseFilesPrivate covers the data directory, the database, and its WAL and shared-memory
// files being readable by the owner only while gofi runs.
//
// This holds for a database others could read too. gofi takes their permissions away as it starts
// and says so once in the log.
func TestDatabaseFilesPrivate(t *testing.T) {
	t.Parallel()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return err
			}

			return os.Chmod(filepath.Join(sb.Data, "gofi.db"), 0o644)
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: nil, Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	sb := tui.Term().Sandbox()

	for name, want := range map[string]os.FileMode{"": 0o700, "gofi.db": 0o600, "gofi.db-wal": 0o600, "gofi.db-shm": 0o600} {
		info, err := os.Stat(filepath.Join(sb.Data, name))
		require.NoError(t, err)
		assert.Equal(t, want, info.Mode().Perm(), "%q in the data directory", name)
	}

	assert.Equal(t, 1, strings.Count(sb.Log(), "made the database files readable by the owner only"))
}
