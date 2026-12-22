// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package settings_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// Settings fixtures.
const (
	// settingsToken is the ListenBrainz token the Settings view links, distinctive so the test can
	// look for it.
	settingsToken = "lb-settings-token-SECRET-4c2e"
	// settingPoll is how often a test reads a setting while it waits for a change.
	settingPoll = 50 * time.Millisecond
)

// openSection opens the Settings view, goes from its Appearance section to another through the
// section list, with the keys as the steps up or down it, and opens the section's controls.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
//   - crumb: the path in the title bar once the section is open.
//   - keys: the steps through the section list.
func openSection(t *testing.T, tui *harness.TUI, crumb string, keys ...string) {
	t.Helper()

	tui.Press(",")
	tui.WaitFor(t, "gofi › Settings › Appearance", suite.ScreenTimeout)
	tui.Press("esc")
	tui.Press(keys...)
	tui.WaitFor(t, "gofi › Settings › "+crumb, suite.ScreenTimeout)
	tui.Press("enter")
}

// settingIs waits for gofi config get to print a setting's value.
//
// Parameters:
//   - t: the test.
//   - sb: the sandbox gofi runs in.
//   - key: the setting's key.
//   - want: the value to wait for.
func settingIs(t *testing.T, sb *harness.Sandbox, key, want string) {
	t.Helper()

	require.Eventually(t, func() bool {
		out, err := sb.Run(t.Context(), "", "config", "get", key)

		return err == nil && out == want+"\n"
	}, suite.ScreenTimeout, settingPoll, "%s reads %s", key, want)
}

// TestSettingsReplayGain covers the Playback section through the real binary:
//   - esc in the Appearance section goes back to the section list.
//   - up twice shows Playback.
//   - enter opens its controls.
//   - right on ReplayGain chooses Track and then Album, which gofi config get reads.
func TestSettingsReplayGain(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)

	openSection(t, tui, "Playback", "up", "up")
	tui.WaitForFunc(t, "the Playback section",
		suite.ContainsAll("Sample rate", "ReplayGain", "Off   Track   Album   Auto", "‹ 0.0 dB ›"), suite.ScreenTimeout)

	tui.Press("down", "right", "right")
	settingIs(t, tui.Term().Sandbox(), "audio.replaygain", "album")
	tui.Snapshot("settings-playback")

	tui.Press("left")
	settingIs(t, tui.Term().Sandbox(), "audio.replaygain", "track")
}

// TestSettingsMusicFolders covers the Library section through the real binary:
//   - Add folder… opens its dialog, which adds a folder to the music folders.
//   - Remove on that folder opens the confirm dialog, whose n keeps it and y removes it.
func TestSettingsMusicFolders(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	sb := tui.Term().Sandbox()

	// The folder is typed under ~, which the dialog expands and the section shows.
	more, shown := filepath.Join(sb.Home, "more"), "~/more"
	require.NoError(t, os.MkdirAll(more, 0o700))

	openSection(t, tui, "Library", "up")
	tui.WaitForFunc(t, "the Library section", suite.ContainsAll("Music folders", "Add folder…", "Rescan now"),
		suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the Add folder dialog", suite.ContainsAll("╭─ Add folder ─", "Folder"), suite.ScreenTimeout)
	tui.Type(shown)
	tui.Press("enter")
	tui.WaitForFunc(t, "the new folder", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Add folder ─") && terminal.Contains(screen, "   "+shown+" ")
	}, suite.ScreenTimeout)
	settingIs(t, sb, "local.paths", sb.Music+"\n"+more)

	tui.Press("down", "down", "enter")
	tui.WaitForFunc(t, "the remove dialog",
		suite.ContainsAll("╭─ Remove "+shown+" ─", "gofi stops scanning this folder.", "Its tracks leave the library."),
		suite.ScreenTimeout)
	tui.Snapshot("settings-remove-folder")

	tui.Press("n")
	tui.WaitForFunc(t, "the dialog closed", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Remove ") && terminal.Contains(screen, "   "+shown+" ")
	}, suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitFor(t, "╭─ Remove "+shown+" ─", suite.ScreenTimeout)
	tui.Press("y")
	tui.WaitForFunc(t, "the folder removed", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Remove ") && !terminal.Contains(screen, "   "+shown+" ")
	}, suite.ScreenTimeout)
	settingIs(t, sb, "local.paths", sb.Music)
}

// TestSettingsLinkListenBrainz covers linking ListenBrainz from the Scrobbling section through
// the real binary:
//   - Link… asks for the secrets file's passphrase on the terminal gofi hands over.
//   - the Link ListenBrainz dialog takes the token masked.
//   - the fake checks the token.
//   - the section shows the service linked as the token's account.
//
// Once gofi quits, the screen, the log, and the other files of the sandbox are free of the token
// and the passphrase.
func TestSettingsLinkListenBrainz(t *testing.T) {
	t.Parallel()

	fake := listenbrainztest.New(t, settingsToken, "nick")
	tui := suite.StartSecrets(t, e2eenv.ListenBrainzEnv+"="+fake.URL())

	openSection(t, tui, "Scrobbling", "down", "down")
	tui.WaitForFunc(t, "the Scrobbling section", suite.ContainsAll("ListenBrainz", "not linked   Link…", "Music servers"),
		suite.ScreenTimeout)

	tui.Press("enter")
	tui.Answer(t, suite.SecretsPrompt, suite.Passphrase)
	tui.WaitForFunc(t, "the Link ListenBrainz dialog",
		suite.ContainsAll("╭─ Link ListenBrainz ─", "listenbrainz.org/settings", "User token"), suite.ScreenTimeout)

	tui.Type(settingsToken)
	tui.WaitFor(t, strings.Repeat("•", len(settingsToken)), suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "ListenBrainz linked", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Link ListenBrainz ─") && terminal.Contains(screen, "✓ linked as nick · 0 queued")
	}, suite.ScreenTimeout)
	tui.Snapshot("settings-listenbrainz-linked")

	out, err := tui.Term().Sandbox().Run(t.Context(), "", "scrobble", "status")
	require.NoError(t, err)
	assert.Regexp(t, `listenbrainz\s+linked as nick`, out)

	suite.NoLeaks(t, tui, settingsToken, suite.Passphrase)
}

// TestSettingsLinkLastfm covers linking Last.fm from the Scrobbling section through the real
// binary:
//   - the Link Last.fm dialog takes the API key and the shared secret masked.
//   - Continue shows the page where the user allows gofi while it waits.
//   - once the fake allows the token, gofi asks for the session, and the dialog shows the account
//     linked.
//   - Done closes the dialog, and the section shows Last.fm linked.
//
// Once gofi quits, none of the API account, the session key, the page, and the passphrase is found
// on the screen, in the log, or in any file of the sandbox.
func TestSettingsLinkLastfm(t *testing.T) {
	t.Parallel()

	fake := lastfmtest.New(t, lastfmtest.E2EAccount())
	tui := suite.StartSecrets(t, e2eenv.LastfmEnv+"="+fake.URL())

	openSection(t, tui, "Scrobbling", "down", "down")
	tui.Press("down", "down", "enter")
	tui.Answer(t, suite.SecretsPrompt, suite.Passphrase)
	tui.WaitForFunc(t, "the Link Last.fm dialog",
		suite.ContainsAll("╭─ Link Last.fm ─", "last.fm/api/account/create", "API key", "Shared secret"), suite.ScreenTimeout)

	tui.Type(lastfmtest.Key)
	tui.Press("tab")
	tui.Type(lastfmtest.Secret)
	tui.WaitFor(t, strings.Repeat("•", len(lastfmtest.Secret)), suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "the wait for approval",
		suite.ContainsAll("Open last.fm/api/auth and allow gofi to scrobble.", "◐ Waiting for approval", "Copy link"),
		suite.ScreenTimeout)
	tui.Snapshot("settings-lastfm-authorize")

	// gofi asks Last.fm every 2 seconds whether the user allowed it. Once it has the session, it
	// stores the three credentials before the dialog shows the account linked. Each phase gets its
	// own wait, so a slow store under load does not eat into the wait for the ask.
	fake.Allow()
	require.Eventually(t, func() bool { return fake.Sessions() == 1 }, suite.ScreenTimeout, settingPoll,
		"gofi asks for the session once the user allows it")
	tui.WaitFor(t, "✓ Linked as "+lastfmtest.User, suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Last.fm linked", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Link Last.fm ─") &&
			terminal.Contains(screen, "✓ linked as "+lastfmtest.User+" · 0 queued   Unlink")
	}, suite.ScreenTimeout)

	out, err := tui.Term().Sandbox().Run(t.Context(), "", "scrobble", "status")
	require.NoError(t, err)
	assert.Regexp(t, `lastfm\s+linked as `+lastfmtest.User, out)

	suite.NoLeaks(t, tui, lastfmtest.Key, lastfmtest.Secret, lastfmtest.Session, lastfmAuthPage, suite.Passphrase)
}
