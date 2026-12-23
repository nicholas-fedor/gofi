// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package signin_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// How the tests run gofi.
const (
	// inShell runs gofi from a shell that stays after ctrl+c. The shell then prints gofi's exit
	// status and the terminal's modes, as gofi leaves them to the next command.
	inShell = `trap : INT; "$0" "$@"; echo "gofi exited $?"; stty -a; echo "modes shown"`
	// noPlex sends a Plex sign-in to an address nothing answers on.
	noPlex = e2eenv.PlexTVEnv + "=http://127.0.0.1:1"
)

// spawnInShell runs gofi in the sandbox from a shell in a new terminal, closed as the test ends.
//
// Parameters:
//   - t: the test.
//   - sb: the sandbox.
//   - args: gofi's arguments.
//
// Returns:
//   - *terminal.Term: the terminal.
func spawnInShell(t *testing.T, sb *harness.Sandbox, args ...string) *terminal.Term {
	t.Helper()

	term, err := terminal.Spawn(t.Context(), &terminal.Spec{
		Binary: "/bin/sh", Dir: sb.Home, Args: append([]string{"-c", inShell, sb.Binary}, args...), Env: sb.Env(),
		Width: suite.FullWidth, Height: suite.FullHeight,
	})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, term.Close()) })

	return term
}

// askInTUI clicks the first run's Plex button. gofi then asks for the passphrase of the secrets file
// on the terminal the TUI hands over.
//
// Parameters:
//   - t: the test.
//   - term: the terminal of a gofi on its first run.
func askInTUI(t *testing.T, term *terminal.Term) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), suite.StartTimeout)
	defer cancel()

	require.NoError(t, term.Wait(ctx, suite.ContainsAll("+ Plex", "Start ▸")))

	col, row, ok := designtest.Locate(term.Screen(), "+ Plex")
	require.True(t, ok)
	require.NoError(t, term.Click(col, row))
}

// interrupt presses ctrl+c at a prompt. It checks that gofi exits and leaves the terminal to the
// shell as it was, which shows what is typed and has nothing more drawn on it.
//
// Parameters:
//   - t: the test.
//   - term: the terminal of a gofi started by [spawnInShell].
//   - prompt: the prompt gofi waits at.
//   - want: what the terminal shows from the prompt to gofi's exit status, line by line.
func interrupt(t *testing.T, term *terminal.Term, prompt string, want ...string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), suite.StartTimeout)
	defer cancel()

	require.NoError(t, term.AwaitPrompt(ctx, prompt))
	require.NoError(t, term.Press("ctrl+c"))
	require.NoError(t, term.WaitFor(ctx, "modes shown"))

	screen := term.Screen()
	require.Greater(t, len(screen), len(want))
	assert.Equal(t, append([]string{prompt}, want...), screen[:len(want)+1])
	assert.Regexp(t, `(?s)\sicanon\s.*\secho\s`, term.Text(), "the terminal takes lines and shows them")
}

// TestInterruptStart covers ctrl+c while gofi asks for the secrets passphrase as it starts. gofi
// quits as it does on ctrl+c in the TUI.
func TestInterruptStart(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	sb := harness.TempSandbox(t, suite.Binary)
	require.NoError(t, setup.AddSubsonic(t.Context(), sb, "Navidrome", server, suite.Passphrase))

	interrupt(t, spawnInShell(t, sb), harness.SecretsPrompt, "gofi exited 0")
}

// TestInterruptCommand covers ctrl+c at the passphrase prompt of gofi auth init, which fails and
// leaves the secrets backend as it was.
func TestInterruptCommand(t *testing.T) {
	t.Parallel()

	sb := harness.TempSandbox(t, suite.Binary)
	term := spawnInShell(t, sb, "auth", "init", "--backend", "file")

	interrupt(t, term, newPassphrasePrompt,
		"gofi: ask for passphrase: read answer: interrupt signal received", "gofi exited 1")

	out, err := sb.Run(t.Context(), "", "config", "get", "secrets.backend")
	require.NoError(t, err)
	assert.Contains(t, out, "keyring")
}

// TestInterruptTUI covers ctrl+c while gofi asks for the secrets passphrase on the terminal its TUI
// hands over.
func TestInterruptTUI(t *testing.T) {
	t.Parallel()

	sb := harness.TempSandbox(t, suite.Binary, noPlex)
	require.NoError(t, sb.InitSecrets(t.Context(), suite.Passphrase))

	term := spawnInShell(t, sb)
	askInTUI(t, term)
	interrupt(t, term, harness.SecretsPrompt, "gofi exited 0")
}

// TestInterruptAttached covers ctrl+c while the TUI of gofi serve asks for the secrets passphrase on
// an attached terminal. The gofi attached exits once gofi serve has let go of the terminal. gofi
// serve runs on, and opens its TUI in the next terminal that attaches.
func TestInterruptAttached(t *testing.T) {
	t.Parallel()

	sb := harness.TempSandbox(t, suite.Binary, noPlex)
	require.NoError(t, sb.InitSecrets(t.Context(), suite.Passphrase))

	svc, err := sb.Serve(t.Context())
	require.NoError(t, err)

	term := spawnInShell(t, sb)

	// gofi serve stops before the terminal closes, so one that still held it cannot keep it open.
	t.Cleanup(func() { assert.NoError(t, svc.Stop()) })

	askInTUI(t, term)
	interrupt(t, term, harness.SecretsPrompt, "gofi exited 0")

	next := harness.StartIn(t, sb, harness.Options{Width: suite.FullWidth, Height: suite.FullHeight})
	next.WaitForFunc(t, "the Welcome dialog", suite.ContainsAll("+ Plex", "Skip"), suite.StartTimeout)
	assert.NotContains(t, next.Term().Text(), "Link Plex")

	next.ClickText("Skip")
	next.WaitForFunc(t, "the Welcome dialog closed", func(screen []string) bool {
		return !terminal.Contains(screen, "Welcome to gofi")
	}, suite.ScreenTimeout)
	next.Press("q")
	next.WaitExit(t, suite.StartTimeout)
}
