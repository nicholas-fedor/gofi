// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
)

// queuedReport returns a report of the play on entry with both services linked and on:
// ListenBrainz working with nothing waiting, and Last.fm failing or not with queued plays
// waiting for it.
func queuedReport(entry uint64, failing bool, queued int) scrobbleStatusMsg {
	return scrobbleStatusMsg{Stream: "", Entry: entry, Services: []scrobble.ServiceReport{
		{Service: scrobble.ListenBrainz, Queued: 0, Play: scrobble.PlaySent, Linked: true, On: true, Failing: false},
		{Service: scrobble.Lastfm, Queued: queued, Play: scrobble.PlayQueued, Linked: true, On: true, Failing: failing},
	}}
}

// TestScrobbled covers the reports through the model: a failing service with nothing waiting
// toasts nothing, the first report of the stretch with plays waiting pushes the board's toast,
// later reports of the stretch push none, a service that works again and fails again toasts
// again, one play reads in the singular, and a service that is not linked or is off toasts
// nothing. The model keeps each report, which the Now playing view shows once it opens.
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
	}
	m.Update(quiet)

	quiet.Services[0].Linked, quiet.Services[0].On = true, false
	_, cmd = m.Update(quiet)
	assert.Nil(t, cmd, "a service not linked, or off, toasts nothing")
	assert.Len(t, m.view.toasts.Shown(), 2)

	m.Update(queuedReport(entry, false, 0))
	assert.Equal(t, scrobble.Report(queuedReport(entry, false, 0)), m.view.scrobble.report)

	press(t, m, keyRune([]rune(nowplaying.ViewKey)[0]))
	assert.Contains(t, plainFrame(m), "Scrobble    ▲ Last.fm  ✓ ListenBrainz")
}

// TestQueuedTitle covers the title of the toast for one play and for several.
func TestQueuedTitle(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1 scrobble queued", queuedTitle(1))
	assert.Equal(t, "3 scrobbles queued", queuedTitle(3))
	assert.Equal(t, "Last.fm", scrobbleName(scrobble.Lastfm))
	assert.Equal(t, "ListenBrainz", scrobbleName(scrobble.ListenBrainz))
	assert.Equal(t, "servers", scrobbleName(scrobble.Servers), "a service the scrobbler does not report")
}
