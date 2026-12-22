// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobbling

import (
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// fakeReports holds a scrobbler's latest report.
type fakeReports struct {
	// report is the latest report.
	report scrobble.Report
}

// errFake is a failure the tests give the fakes.
var errFake = errors.New("fake failure")

// Report returns the latest report.
//
// Returns:
//   - scrobble.Report: the report.
func (f *fakeReports) Report() scrobble.Report {
	return f.report
}

// boardSection returns the Scrobbling section the Scrobbling board shows.
//
// ListenBrainz is linked as nick, Last.fm is not linked, and the scrobbler reported nothing.
//
// It has nothing to read or unlink the links with, and runs its calls at once under the test's
// context.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the section.
func boardSection(t *testing.T) *State {
	t.Helper()

	section := New(&view.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, settingstest.NewHost(), &Deps{
		Links: nil, Scrobble: &fakeReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 0}},
		ServiceName: scrobble.LabelOf,
	})
	section.links = settingstest.BoardLinks()

	return section
}

// TestScrobbleLines covers the Scrobbling section.
//
// ListenBrainz and Last.fm come first, each with its link and its Send plays toggle. Then come the
// music servers' toggle and radio-browser.info's, which is on by default. The link row requests
// from the caller the question before an unlink for a linked service, and the link dialog for one
// that is not.
func TestScrobbleLines(t *testing.T) {
	t.Parallel()

	state := boardSection(t)
	lines := state.Lines("Scrobbling")

	assert.Equal(t, []string{
		"ListenBrainz", sendPlaysCopy, "Last.fm", sendPlaysCopy, serversCopy, clicksCopy,
	}, settingstest.Labels(lines))

	at := slices.IndexFunc(lines, func(line pane.Line) bool { return line.Label == clicksCopy })
	require.GreaterOrEqual(t, at, 0)
	require.NotNil(t, lines[at].Act)
	assert.Equal(t, settings.ReportClicksKey, lines[at].Act.Key)
	assert.Equal(t, 0, lines[at].Value.Chosen, "On is chosen by default")
	unlink, ok := lines[2].Act.Press(0)().(ask.SecretsMsg)
	require.True(t, ok, "an unlink waits for the secrets store")

	question, ok := unlink.Then.(ask.ConfirmMsg)
	require.True(t, ok)
	assert.Equal(t, "Unlink ListenBrainz", question.Title)
	assert.Equal(t, unlinkCopy, question.Button)

	assert.Equal(t, ask.SecretsMsg{Then: ask.LinkScrobbleMsg{Service: scrobble.Lastfm}, Err: nil}, lines[9].Act.Press(0)())
	assert.Equal(t, settings.ListenBrainzKey, lines[5].Act.Key)
}

// TestLinkValue covers how a service's row shows its link. It is linked as its account with the
// plays that wait for it, linked to an account not read yet, or not linked.
//
// The scrobbler's report counts the plays while it has one, and the links say whether the service
// is linked.
func TestLinkValue(t *testing.T) {
	t.Parallel()

	state := boardSection(t)

	assert.Equal(t, pane.StatusValue(style.GlyphDone, theme.Success, "linked as nick · 0 queued", unlinkCopy),
		state.linkValue(scrobble.ListenBrainz))
	assert.Equal(t, pane.StatusValue("", theme.Text, sourcecard.NotLinkedCopy, linkButtonCopy), state.linkValue(scrobble.Lastfm))

	state.links[0].Queued = 4
	assert.Equal(t, "linked as nick · 4 queued", state.linkValue(scrobble.ListenBrainz).Text, "the links count")

	reports := &fakeReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 0}}
	state.deps.Scrobble = reports
	reports.report.Services = []scrobble.ServiceReport{
		{Service: scrobble.ListenBrainz, Queued: 2, Play: scrobble.PlayNone, Linked: true, On: true, Failing: false},
		{Service: scrobble.Lastfm, Queued: 1, Play: scrobble.PlayNone, Linked: true, On: true, Failing: false},
	}
	assert.Equal(t, "linked as nick · 2 queued", state.linkValue(scrobble.ListenBrainz).Text, "the report counts")
	assert.Equal(t, sourcecard.NotLinkedCopy, state.linkValue(scrobble.Lastfm).Text, "the links say Last.fm is not linked")

	state.links = nil
	assert.Equal(t, "linked · 1 queued", state.linkValue(scrobble.Lastfm).Text, "before the links are read")

	state.deps.Scrobble = nil
	assert.Equal(t, sourcecard.NotLinkedCopy, state.linkValue(scrobble.Lastfm).Text)
}

// TestLoadLinks covers reading the links with nothing to read with, with a read that succeeds, and
// with a failed read.
func TestLoadLinks(t *testing.T) {
	t.Parallel()

	state := boardSection(t)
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

// TestUnlinkQuestion covers the question before a service is unlinked, which shows the account,
// unless the link has none, and counts the queued plays the unlink drops.
func TestUnlinkQuestion(t *testing.T) {
	t.Parallel()

	// tests lists queued plays and the line that counts them.
	tests := []struct {
		user   string
		want   []ask.ConfirmLine
		queued int
	}{
		{"", []ask.ConfirmLine{{Text: nothingQueuedCopy, Tone: theme.TextDim}}, 0},
		{"", []ask.ConfirmLine{{Text: "Drops 1 queued play", Tone: theme.TextDim}}, 1},
		{settingstest.BoardUser, []ask.ConfirmLine{
			{Text: "linked as " + settingstest.BoardUser, Tone: theme.TextMuted},
			{Text: "Drops 1,500 queued plays", Tone: theme.TextDim},
		}, 1500},
	}

	for _, tt := range tests {
		t.Run(tt.want[len(tt.want)-1].Text, func(t *testing.T) {
			t.Parallel()

			state := boardSection(t)
			state.links = []scrobble.Status{{Service: scrobble.Lastfm, User: tt.user, Queued: tt.queued, Linked: true}}

			question := state.unlinkQuestion(scrobble.Lastfm)
			assert.Equal(t, "Unlink Last.fm", question.Title)
			assert.Equal(t, unlinkCopy, question.Button)
			assert.Equal(t, tt.want, question.Lines)
		})
	}
}

// TestUnlink covers the question's yes, which unlinks the service and reads the links again, a
// failed unlink, which also requests its log, and a section without the links, which unlinks
// nothing.
func TestUnlink(t *testing.T) {
	t.Parallel()

	state := boardSection(t)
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
	assert.Equal(t, ask.LogMsg{Err: errFake, Msg: "could not unlink the scrobbling service"}, batch[0]())
}
