// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// Settings fixtures.
const (
	// settingsToken is the ListenBrainz token the Settings view links, distinctive so the test
	// can look for it.
	settingsToken = "lb-settings-token-SECRET-4c2e"
	// secretsPrompt is what gofi asks before it unlocks the secrets file.
	secretsPrompt = "Secrets passphrase:"
	// settingPoll is how often a test reads a setting while it waits for a change.
	settingPoll = 50 * time.Millisecond
)

// openSection opens the Settings view and goes from its Appearance section to another through
// the section list. The keys are the steps up or down the list. Then it opens the section's
// controls.
func openSection(t *testing.T, tui *harness.TUI, crumb string, keys ...string) {
	t.Helper()

	tui.Press(",")
	tui.WaitFor(t, "gofi › Settings › Appearance", screenTimeout)
	tui.Press("esc")
	tui.Press(keys...)
	tui.WaitFor(t, "gofi › Settings › "+crumb, screenTimeout)
	tui.Press("enter")
}

// settingIs waits for gofi config get to print a setting's value.
func settingIs(t *testing.T, sb *harness.Sandbox, key, want string) {
	t.Helper()

	require.Eventually(t, func() bool {
		out, err := sb.Run(t.Context(), "", "config", "get", key)

		return err == nil && out == want+"\n"
	}, screenTimeout, settingPoll, "%s reads %s", key, want)
}

// startSecrets starts gofi with the default library and an encrypted secrets file. Nothing
// unlocks the file at start, since nothing is linked yet. gofi reaches the fakes the environment
// names. The sandbox outlives gofi so its files can be read after it quits. It goes when the test
// ends, once gofi has closed.
func startSecrets(t *testing.T, env ...string) *harness.TUI {
	t.Helper()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return err
			}

			return sb.InitSecrets(ctx, passphrase)
		},
		Binary: binary, Passphrase: "", Args: nil, Env: env, Width: fullWidth, Height: fullHeight, Keep: true,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	return tui
}

// noLeaks quits gofi. Then it checks that no credential reached the screen, the log or any file
// of the sandbox, the database and the caches among them.
func noLeaks(t *testing.T, tui *harness.TUI, credentials ...string) {
	t.Helper()

	tui.Close()

	output, log := tui.Term().Output(), tui.Sandbox().Log()
	for _, credential := range credentials {
		assert.NotContains(t, output, credential, "no credential reaches the screen")
		assert.NotContains(t, log, credential, "no credential reaches the log")
	}

	leaks, err := tui.Sandbox().Leaks(credentials...)
	require.NoError(t, err)
	assert.Empty(t, leaks, "no credential reaches a file of the sandbox")
}

// TestSettingsReplayGain covers the Playback section through the real binary:
//   - esc in the Appearance section goes back to the section list.
//   - up twice shows Playback.
//   - enter opens its controls.
//   - right on ReplayGain chooses Track and then Album, which gofi config get reads.
func TestSettingsReplayGain(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	openSection(t, tui, "Playback", "up", "up")
	tui.WaitForFunc(t, "the Playback section",
		containsAll("Sample rate", "ReplayGain", "Off   Track   Album   Auto", "‹ 0.0 dB ›"), screenTimeout)

	tui.Press("down", "right", "right")
	settingIs(t, tui.Sandbox(), "audio.replaygain", "album")
	tui.Snapshot("settings-playback")

	tui.Press("left")
	settingIs(t, tui.Sandbox(), "audio.replaygain", "track")
}

// TestSettingsMusicFolders covers the Library section through the real binary:
//   - Add folder… opens its dialog, which adds a folder to the music folders.
//   - Remove on that folder asks the confirm dialog, whose n keeps it and y removes it.
func TestSettingsMusicFolders(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	sb := tui.Sandbox()

	// The folder is typed under ~, which the dialog expands. The section shows it so.
	more, shown := filepath.Join(sb.Home, "more"), "~/more"
	require.NoError(t, os.MkdirAll(more, 0o700))

	openSection(t, tui, "Library", "up")
	tui.WaitForFunc(t, "the Library section", containsAll("Music folders", "Add folder…", "Rescan now"),
		screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the Add folder dialog", containsAll("╭─ Add folder ─", "Folder"), screenTimeout)
	tui.Type(shown)
	tui.Press("enter")
	tui.WaitForFunc(t, "the new folder", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Add folder ─") && terminal.Contains(screen, "   "+shown+" ")
	}, screenTimeout)
	settingIs(t, sb, "local.paths", sb.Music+"\n"+more)

	tui.Press("down", "down", "enter")
	tui.WaitForFunc(t, "the remove dialog",
		containsAll("╭─ Remove "+shown+" ─", "gofi stops scanning this folder.", "Its tracks leave the library."),
		screenTimeout)
	tui.Snapshot("settings-remove-folder")

	tui.Press("n")
	tui.WaitForFunc(t, "the dialog closed", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Remove ") && terminal.Contains(screen, "   "+shown+" ")
	}, screenTimeout)

	tui.Press("enter")
	tui.WaitFor(t, "╭─ Remove "+shown+" ─", screenTimeout)
	tui.Press("y")
	tui.WaitForFunc(t, "the folder removed", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Remove ") && !terminal.Contains(screen, "   "+shown+" ")
	}, screenTimeout)
	settingIs(t, sb, "local.paths", sb.Music)
}

// TestSettingsLinkListenBrainz covers linking ListenBrainz from the Scrobbling section through
// the real binary:
//   - Link… asks for the secrets file's passphrase on the terminal gofi hands over.
//   - the Link ListenBrainz dialog takes the token masked.
//   - the fake checks the token.
//   - the section shows the service linked as the token's account.
//
// Once gofi quits, neither the token nor the passphrase is found on the screen, in the log or in
// any other file of the sandbox.
func TestSettingsLinkListenBrainz(t *testing.T) {
	t.Parallel()

	fake := listenbrainztest.New(t, settingsToken, "nick")
	tui := startSecrets(t, e2eenv.ListenBrainzEnv+"="+fake.URL())

	openSection(t, tui, "Scrobbling", "down", "down")
	tui.WaitForFunc(t, "the Scrobbling section", containsAll("ListenBrainz", "not linked   Link…", "Music servers"),
		screenTimeout)

	tui.Press("enter")
	tui.Answer(t, secretsPrompt, passphrase)
	tui.WaitForFunc(t, "the Link ListenBrainz dialog",
		containsAll("╭─ Link ListenBrainz ─", "listenbrainz.org/settings", "User token"), screenTimeout)

	tui.Type(settingsToken)
	tui.WaitFor(t, strings.Repeat("•", len(settingsToken))+"▏", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "ListenBrainz linked", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Link ListenBrainz ─") && terminal.Contains(screen, "✓ linked as nick · 0 queued")
	}, screenTimeout)
	tui.Snapshot("settings-listenbrainz-linked")

	out, err := tui.Sandbox().Run(t.Context(), "", "scrobble", "status")
	require.NoError(t, err)
	assert.Regexp(t, `listenbrainz\s+linked as nick`, out)

	noLeaks(t, tui, settingsToken, passphrase)
}

// TestSettingsLinkLastfm covers linking Last.fm from the Scrobbling section through the real
// binary:
//   - the Link Last.fm dialog takes the API key and the shared secret masked.
//   - Continue shows the page where the user allows gofi while it waits.
//   - once the fake allows the token, gofi asks for the session, and the dialog shows the account
//     linked.
//   - Done closes the dialog, and the section shows Last.fm linked.
//
// Once gofi quits, none of the API account, the session key, the page and the passphrase is found
// on the screen, in the log or in any file of the sandbox.
func TestSettingsLinkLastfm(t *testing.T) {
	t.Parallel()

	fake := lastfmtest.New(t, lastfmtest.E2EAccount())
	tui := startSecrets(t, e2eenv.LastfmEnv+"="+fake.URL())

	openSection(t, tui, "Scrobbling", "down", "down")
	tui.Press("down", "down", "enter")
	tui.Answer(t, secretsPrompt, passphrase)
	tui.WaitForFunc(t, "the Link Last.fm dialog",
		containsAll("╭─ Link Last.fm ─", "last.fm/api/account/create", "API key", "Shared secret"), screenTimeout)

	tui.Type(lastfmtest.Key)
	tui.Press("tab")
	tui.Type(lastfmtest.Secret)
	tui.WaitFor(t, strings.Repeat("•", len(lastfmtest.Secret))+"▏", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "the wait for approval",
		containsAll("Open last.fm/api/auth and allow gofi to scrobble.", "◐ Waiting for approval", "Copy link"),
		screenTimeout)
	tui.Snapshot("settings-lastfm-authorize")

	// gofi asks Last.fm every 2 seconds whether the user allowed it. Once it has the session, it
	// stores the three credentials before the dialog shows the account linked. Each phase gets
	// its own wait, so a slow store under load does not eat into the wait for the ask.
	fake.Allow()
	require.Eventually(t, func() bool { return fake.Sessions() == 1 }, screenTimeout, settingPoll,
		"gofi asks for the session once the user allows it")
	tui.WaitFor(t, "✓ Linked as "+lastfmtest.User, screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Last.fm linked", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Link Last.fm ─") &&
			terminal.Contains(screen, "✓ linked as "+lastfmtest.User+" · 0 queued   Unlink")
	}, screenTimeout)

	out, err := tui.Sandbox().Run(t.Context(), "", "scrobble", "status")
	require.NoError(t, err)
	assert.Regexp(t, `lastfm\s+linked as `+lastfmtest.User, out)

	noLeaks(t, tui, lastfmtest.Key, lastfmtest.Secret, lastfmtest.Session, lastfmAuthPage, passphrase)
}
