// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// TestScrobbleLines covers the Scrobbling section. ListenBrainz and Last.fm come first, each with
// its link and its Send plays toggle. Then come the music servers' toggle and
// radio-browser.info's, which is on by default. The link row asks the caller to unlink a linked
// service and to link one that is not.
func TestScrobbleLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")
	lines := state.scrobbleLines()

	assert.Equal(t, []string{
		"ListenBrainz", sendPlaysCopy, "Last.fm", sendPlaysCopy, serversCopy, clicksCopy,
	}, labels(lines))

	at := slices.IndexFunc(lines, func(line paneLine) bool { return line.label == clicksCopy })
	require.GreaterOrEqual(t, at, 0)
	require.NotNil(t, lines[at].act)
	assert.Equal(t, settings.ReportClicksKey, lines[at].act.key)
	assert.Equal(t, 0, lines[at].value.chosen, "On is chosen by default")
	unlink, ok := lines[2].act.press(0)().(panel.SecretsMsg)
	require.True(t, ok, "an unlink waits for the secrets store")

	question, ok := unlink.Then.(panel.ConfirmMsg)
	require.True(t, ok)
	assert.Equal(t, "Unlink ListenBrainz", question.Title)
	assert.Equal(t, UnlinkCopy, question.Button)

	assert.Equal(t, panel.SecretsMsg{Then: panel.LinkScrobbleMsg{Service: scrobble.Lastfm}, Err: nil}, lines[9].act.press(0)())
	assert.Equal(t, settings.ListenBrainzKey, lines[5].act.key)
}

// TestLinkValue covers how a service's row shows its link: linked as its account with the plays
// that wait for it, linked to an account not read yet, and not linked. The scrobbler's report
// counts the plays while it has one, and the links say whether the service is linked.
func TestLinkValue(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")

	assert.Equal(t, statusValue(style.GlyphDone, theme.Success, "linked as nick · 0 queued", UnlinkCopy),
		state.linkValue(scrobble.ListenBrainz))
	assert.Equal(t, statusValue("", theme.Text, sourcecard.NotLinkedCopy, linkButtonCopy), state.linkValue(scrobble.Lastfm))

	state.links[0].Queued = 4
	assert.Equal(t, "linked as nick · 4 queued", state.linkValue(scrobble.ListenBrainz).text, "the links count")

	reports := &fakeReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 0}}
	state.deps.Scrobble = reports
	reports.report.Services = []scrobble.ServiceReport{
		{Service: scrobble.ListenBrainz, Queued: 2, Play: scrobble.PlayNone, Linked: true, On: true, Failing: false},
		{Service: scrobble.Lastfm, Queued: 1, Play: scrobble.PlayNone, Linked: true, On: true, Failing: false},
	}
	assert.Equal(t, "linked as nick · 2 queued", state.linkValue(scrobble.ListenBrainz).text, "the report counts")
	assert.Equal(t, sourcecard.NotLinkedCopy, state.linkValue(scrobble.Lastfm).text, "the links say Last.fm is not linked")

	state.links = nil
	assert.Equal(t, "linked · 1 queued", state.linkValue(scrobble.Lastfm).text, "before the links are read")

	state.deps.Scrobble = nil
	assert.Equal(t, sourcecard.NotLinkedCopy, state.linkValue(scrobble.Lastfm).text)
}

// TestLoadLinks covers reading the links: nothing to read with, a read that lands, and a failed
// read.
func TestLoadLinks(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")
	assert.Nil(t, state.LoadLinks())

	statuses := []scrobble.Status{{Service: scrobble.Lastfm, User: "fm", Queued: 0, Linked: true}}
	state.deps.Links = &settingstest.ScrobbleLinks{Statuses: statuses, Err: nil}

	msg, ok := state.LoadLinks()().(LinksMsg)
	require.True(t, ok)
	assert.Equal(t, LinksMsg{Err: nil, statuses: statuses}, msg)

	state.deps.Links = &settingstest.ScrobbleLinks{Statuses: nil, Err: errFake}

	msg, ok = state.LoadLinks()().(LinksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)
}

// TestUnlinkQuestion covers the question before a service is unlinked: it names the account, and
// its line counts the queued plays the unlink drops. A link with no account names none.
func TestUnlinkQuestion(t *testing.T) {
	t.Parallel()

	// tests lists queued plays and the line that counts them.
	tests := []struct {
		user   string
		want   []panel.ConfirmLine
		queued int
	}{
		{"", []panel.ConfirmLine{{Text: nothingQueuedCopy, Tone: theme.TextDim}}, 0},
		{"", []panel.ConfirmLine{{Text: "Drops 1 queued play", Tone: theme.TextDim}}, 1},
		{settingstest.BoardUser, []panel.ConfirmLine{
			{Text: "linked as " + settingstest.BoardUser, Tone: theme.TextMuted},
			{Text: "Drops 1,500 queued plays", Tone: theme.TextDim},
		}, 1500},
	}

	for _, tt := range tests {
		t.Run(tt.want[len(tt.want)-1].Text, func(t *testing.T) {
			t.Parallel()

			state := settingsBoardState(t, "settings-scrobbling-120x36")
			state.links = []scrobble.Status{{Service: scrobble.Lastfm, User: tt.user, Queued: tt.queued, Linked: true}}

			question := state.unlinkQuestion(scrobble.Lastfm)
			assert.Equal(t, "Unlink Last.fm", question.Title)
			assert.Equal(t, UnlinkCopy, question.Button)
			assert.Equal(t, tt.want, question.Lines)
		})
	}
}

// TestUnlink covers the question's yes, which unlinks the service and reads the links again, and
// a failed unlink, which also asks for its log. Nothing unlinks without the links.
func TestUnlink(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")
	assert.Nil(t, state.unlink(scrobble.Lastfm), "nothing to unlink with")

	links := &settingstest.ScrobbleLinks{Statuses: nil, Err: nil}
	state.deps.Links = links

	cmd, ok := state.Update(state.unlinkQuestion(scrobble.Lastfm).Yes()())
	require.True(t, ok)
	assert.Equal(t, []string{scrobble.Lastfm}, links.Unlinked)

	_, read := cmd().(LinksMsg)
	assert.True(t, read, "the links are read again")

	links.UnlinkErr = errFake

	cmd, ok = state.Update(state.unlink(scrobble.Lastfm)())
	require.True(t, ok)

	batch, isBatch := cmd().(tea.BatchMsg)
	require.True(t, isBatch)
	assert.Equal(t, panel.LogMsg{Err: errFake, Msg: "could not unlink the scrobbling service"}, batch[0]())
}

// TestScrobbleReportClicks covers radio-browser.info's toggle under the cursor: right writes Off
// through the settings writer at once, and enter writes On again.
func TestScrobbleReportClicks(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-scrobbling-120x36")
	rig.press(t, "down", "down", "down")
	require.Equal(t, 5, rig.state.stop(), "the cursor is on radio-browser.info")

	rig.press(t, "right")
	assert.False(t, rig.state.values.On(settings.ReportClicksKey))

	rig.press(t, "enter")
	assert.True(t, rig.state.values.On(settings.ReportClicksKey))
	assert.Equal(t, []string{
		settings.ReportClicksKey + "=" + settings.TextFalse, settings.ReportClicksKey + "=" + settings.TextTrue,
	}, rig.store.Writes())
}
