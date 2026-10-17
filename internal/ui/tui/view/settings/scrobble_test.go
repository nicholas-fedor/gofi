// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// TestScrobbleLines covers the Scrobbling section: ListenBrainz and Last.fm, each with its link
// and its Send plays toggle, then the music servers' toggle and radio-browser.info's, which is
// on by default. The link row asks the caller to unlink a linked service and to link one that is
// not.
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
	assert.Equal(t, stations.ReportClicksKey, lines[at].act.key)
	assert.Equal(t, 0, lines[at].value.chosen, "On is chosen by default")
	assert.Equal(t, ActionMsg{Arg: scrobble.ListenBrainz, Act: ActionUnlink}, lines[2].act.press(0)())
	assert.Equal(t, ActionMsg{Arg: scrobble.Lastfm, Act: ActionLink}, lines[9].act.press(0)())
	assert.Equal(t, listenBrainzSendKey, lines[5].act.key)
}

// TestLinkValue covers how a service's row shows its link: linked as its account with the plays
// that wait for it, linked to an account not read yet, and not linked. The scrobbler's report
// counts the plays while it has one, and the links say whether the service is linked.
func TestLinkValue(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")

	assert.Equal(t, statusValue(style.GlyphDone, theme.Success, "linked as nick · 0 queued", UnlinkCopy),
		state.linkValue(scrobble.ListenBrainz))
	assert.Equal(t, statusValue("", theme.Text, sourcesview.NotLinkedCopy, linkButtonCopy), state.linkValue(scrobble.Lastfm))

	state.links[0].Queued = 4
	assert.Equal(t, "linked as nick · 4 queued", state.linkValue(scrobble.ListenBrainz).text, "the links count")

	reports := &fakeReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 0}}
	state.deps.Scrobble = reports
	reports.report.Services = []scrobble.ServiceReport{
		{Service: scrobble.ListenBrainz, Queued: 2, Play: scrobble.PlayNone, Linked: true, On: true, Failing: false},
		{Service: scrobble.Lastfm, Queued: 1, Play: scrobble.PlayNone, Linked: true, On: true, Failing: false},
	}
	assert.Equal(t, "linked as nick · 2 queued", state.linkValue(scrobble.ListenBrainz).text, "the report counts")
	assert.Equal(t, sourcesview.NotLinkedCopy, state.linkValue(scrobble.Lastfm).text, "the links say Last.fm is not linked")

	state.links = nil
	assert.Equal(t, "linked · 1 queued", state.linkValue(scrobble.Lastfm).text, "before the links are read")

	state.deps.Scrobble = nil
	assert.Equal(t, sourcesview.NotLinkedCopy, state.linkValue(scrobble.Lastfm).text)
}

// TestLoadLinks covers reading the links: nothing to read with, a read that lands, and a failed
// read.
func TestLoadLinks(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")
	assert.Nil(t, state.LoadLinks())

	statuses := []scrobble.Status{{Service: scrobble.Lastfm, User: "fm", Queued: 0, Linked: true}}
	state.deps.Links = &designtest.ScrobbleLinks{Statuses: statuses, Err: nil}

	msg, ok := state.LoadLinks()().(LinksMsg)
	require.True(t, ok)
	assert.Equal(t, LinksMsg{Err: nil, statuses: statuses}, msg)

	state.deps.Links = &designtest.ScrobbleLinks{Statuses: nil, Err: errFake}

	msg, ok = state.LoadLinks()().(LinksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)
}

// TestScrobbleReportClicks covers radio-browser.info's toggle under the cursor: right writes Off
// through the settings writer at once, and enter writes On again.
func TestScrobbleReportClicks(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-scrobbling-120x36")
	rig.press(t, "down", "down", "down")
	require.Equal(t, 5, rig.state.stop(), "the cursor is on radio-browser.info")

	rig.press(t, "right")
	assert.False(t, rig.state.values.on(stations.ReportClicksKey))

	rig.press(t, "enter")
	assert.True(t, rig.state.values.on(stations.ReportClicksKey))
	assert.Equal(t, []string{
		stations.ReportClicksKey + "=" + textFalse, stations.ReportClicksKey + "=" + textTrue,
	}, rig.store.Writes())
}
