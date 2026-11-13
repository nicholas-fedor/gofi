// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// queuedReport returns a report of the play on entry with both services linked and on:
// ListenBrainz working with nothing waiting, and Last.fm failing or not with queued plays
// waiting for it.
func queuedReport(entry uint64, failing bool, queued int) live.ScrobbleMsg {
	return live.ScrobbleMsg{Stream: "", Entry: entry, Services: []scrobble.ServiceReport{
		{
			Service: scrobble.ListenBrainz, Queued: 0, Play: scrobble.PlaySent, Linked: true, On: true, Failing: false,
			Refused: false,
		},
		{
			Service: scrobble.Lastfm, Queued: queued, Play: scrobble.PlayQueued, Linked: true, On: true, Failing: failing,
			Refused: false,
		},
	}}
}

// TestScrobbled covers the reports through the model. A failing service with nothing waiting toasts
// nothing. The first report of the stretch with plays waiting pushes the board's toast, and later
// reports of the stretch push none. A service that works again and fails again toasts again. One
// play reads in the singular. A service that is not linked or is off toasts nothing. The model
// keeps each report, which the Now playing view shows once it opens.
func TestScrobbled(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	entry := m.state.Current

	_, cmd := m.Update(queuedReport(entry, true, 0))
	assert.Nil(t, cmd, "nothing waits yet")
	assert.Empty(t, titlesOf(&m.view.toasts))

	_, cmd = m.Update(queuedReport(entry, true, 3))
	assert.NotNil(t, cmd, "the info toast has a timer")
	require.Equal(t, []string{"3 scrobbles queued"}, titlesOf(&m.view.toasts))
	assert.Equal(t, "Sent when Last.fm is reachable", m.view.toasts.Shown()[0].Body)

	_, cmd = m.Update(queuedReport(entry, true, 4))
	assert.Nil(t, cmd, "the same stretch toasts once")

	m.Update(queuedReport(entry, false, 0))
	m.Update(queuedReport(entry, true, 1))
	assert.Equal(t, []string{"3 scrobbles queued", "1 scrobble queued"}, titlesOf(&m.view.toasts))

	quiet := queuedReport(entry, false, 0)
	quiet.Services[0] = scrobble.ServiceReport{
		Service: scrobble.ListenBrainz, Queued: 2, Play: scrobble.PlayQueued, Linked: false, On: true, Failing: true,
		Refused: false,
	}
	m.Update(quiet)

	quiet.Services[0].Linked, quiet.Services[0].On = true, false
	_, cmd = m.Update(quiet)
	assert.Nil(t, cmd, "a service not linked, or off, toasts nothing")
	assert.Len(t, m.view.toasts.Shown(), 2)

	m.Update(queuedReport(entry, false, 0))
	assert.Equal(t, scrobble.Report(queuedReport(entry, false, 0)), m.view.scrobble.Report())

	press(t, m, keyRune([]rune(keymap.NowPlaying)[0]))
	assert.Contains(t, plainFrame(m), "Scrobble    ▲ Last.fm  ✓ ListenBrainz")
}

// TestScrobbledRefused covers a service that refused the sign-in. Its first report pushes the
// board's warning toast in place of the queued toast, and reads the links again. Later reports of
// the refusal push nothing. Once the service is linked again, a new refusal toasts again.
func TestScrobbledRefused(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	entry := m.state.Current
	refused := queuedReport(entry, false, 0)
	refused.Services[0].Queued, refused.Services[0].Refused = 3, true

	_, cmd := m.Update(refused)
	require.NotNil(t, cmd)
	require.Equal(t, []string{"ListenBrainz refused the sign-in"}, titlesOf(&m.view.toasts))
	assert.Equal(t, "Open Settings › Scrobbling to sign in again", m.view.toasts.Shown()[0].Body)
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	assert.Equal(t, ask.ScrobbleChangedMsg{}, batch[0](), "the links are read again")

	refused.Services[0].Failing = true

	_, cmd = m.Update(refused)
	assert.Nil(t, cmd, "a refusal toasts once, and never as queued")

	m.Update(queuedReport(entry, false, 0))

	_, cmd = m.Update(refused)
	assert.NotNil(t, cmd, "a new refusal after a link toasts again")
}

// TestQueuedTitle covers the title of the toast for one play and for several.
func TestQueuedTitle(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1 scrobble queued", queuedTitle(1))
	assert.Equal(t, "3 scrobbles queued", queuedTitle(3))
	assert.Equal(t, "Last.fm", scrobble.LabelOf(scrobble.Lastfm))
	assert.Equal(t, "ListenBrainz", scrobble.LabelOf(scrobble.ListenBrainz))
	assert.Equal(t, "servers", scrobble.LabelOf(scrobble.Servers), "a service the scrobbler does not report")
}

// TestScrobbleChanged covers the command that tells the Settings view a service was linked or
// unlinked.
func TestScrobbleChanged(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ask.ScrobbleChangedMsg{}, scrobbleChanged()())
}
