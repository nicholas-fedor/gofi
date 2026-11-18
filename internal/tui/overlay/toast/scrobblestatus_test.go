// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast_test

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// queuedReport returns a report of the play on entry with both services linked and on.
//
// ListenBrainz works with nothing waiting. Last.fm fails or not, with queued plays waiting for it.
//
// Parameters:
//   - entry: the queue entry the report is of.
//   - failing: whether Last.fm fails.
//   - queued: how many plays wait for Last.fm.
//
// Returns:
//   - live.ScrobbleMsg: the report.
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

// TestScrobbled covers the reports through the TUI.
//
// A failing service with nothing waiting toasts nothing. The first report of the stretch with plays
// waiting pushes the board's toast, and later reports of the stretch push none. A service that
// works again and fails again toasts again. One play reads in the singular. A service that is not
// linked or is off toasts nothing. The TUI keeps each report, which the Now playing view shows once
// it opens.
func TestScrobbled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t)
		entry := designtest.QueueState().Current

		cmd := r.Update(queuedReport(entry, true, 0))
		assert.Nil(t, cmd, "nothing waits yet")
		assert.Empty(t, titlesOf(r))

		cmd = r.Update(queuedReport(entry, true, 3))
		assert.NotNil(t, cmd, "the info toast has a timer")
		require.Equal(t, []string{"3 scrobbles queued"}, titlesOf(r))
		assert.Equal(t, "Sent when Last.fm is reachable", r.Toasts()[0].Body)

		cmd = r.Update(queuedReport(entry, true, 4))
		assert.Nil(t, cmd, "the same stretch toasts once")

		r.Update(queuedReport(entry, false, 0))
		r.Update(queuedReport(entry, true, 1))
		assert.Equal(t, []string{"3 scrobbles queued", "1 scrobble queued"}, titlesOf(r))

		quiet := queuedReport(entry, false, 0)
		quiet.Services[0] = scrobble.ServiceReport{
			Service: scrobble.ListenBrainz, Queued: 2, Play: scrobble.PlayQueued, Linked: false, On: true, Failing: true,
			Refused: false,
		}
		r.Update(quiet)

		quiet.Services[0].Linked, quiet.Services[0].On = true, false
		cmd = r.Update(quiet)
		assert.Nil(t, cmd, "a service not linked, or off, toasts nothing")
		assert.Len(t, r.Toasts(), 2)

		// The last report shows Last.fm queued and ListenBrainz sent in the Now playing view.
		r.Update(queuedReport(entry, false, 0))

		r.Press(keymap.NowPlaying)
		assert.Contains(t, r.Frame(), "Scrobble    ▲ Last.fm  ✓ ListenBrainz")
	})
}

// TestScrobbledRefused covers a service that refused the sign-in.
//
// Its first report pushes the board's warning toast in place of the queued toast, and reads the
// links again. Later reports of the refusal push nothing. Once the service is linked again, a new
// refusal toasts again.
func TestScrobbledRefused(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t)
		entry := designtest.QueueState().Current
		refused := queuedReport(entry, false, 0)
		refused.Services[0].Queued, refused.Services[0].Refused = 3, true

		cmd := r.Update(refused)
		require.NotNil(t, cmd)
		require.Equal(t, []string{"ListenBrainz refused the sign-in"}, titlesOf(r))
		assert.Equal(t, "Open Settings › Scrobbling to sign in again", r.Toasts()[0].Body)
		batch, ok := cmd().(tea.BatchMsg)
		require.True(t, ok)
		assert.Equal(t, ask.ScrobbleChangedMsg{}, batch[0](), "the links are read again")

		refused.Services[0].Failing = true

		cmd = r.Update(refused)
		assert.Nil(t, cmd, "a refusal toasts once, and never as queued")

		r.Update(queuedReport(entry, false, 0))

		cmd = r.Update(refused)
		assert.NotNil(t, cmd, "a new refusal after a link toasts again")
	})
}

// TestQueuedTitle covers the title of the toast for one play and for several, and the names the
// toasts give the services.
func TestQueuedTitle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t)
		entry := designtest.QueueState().Current

		r.Update(queuedReport(entry, true, 1))
		r.Update(queuedReport(entry, false, 0))
		r.Update(queuedReport(entry, true, 3))

		assert.Equal(t, []string{"1 scrobble queued", "3 scrobbles queued"}, titlesOf(r))
	})

	assert.Equal(t, "Last.fm", scrobble.LabelOf(scrobble.Lastfm))
	assert.Equal(t, "ListenBrainz", scrobble.LabelOf(scrobble.ListenBrainz))
	assert.Equal(t, "servers", scrobble.LabelOf(scrobble.Servers), "a service the scrobbler does not report")
}

// TestScrobbleChanged covers the command that tells the Settings view a service was linked or
// unlinked, which a refused sign-in starts.
func TestScrobbleChanged(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t)
		refused := queuedReport(designtest.QueueState().Current, false, 0)
		refused.Services[0].Refused = true

		batch, ok := delivered(r.Update(refused)).(tea.BatchMsg)
		require.True(t, ok)
		require.NotEmpty(t, batch)
		assert.Equal(t, ask.ScrobbleChangedMsg{}, batch[0]())
	})
}
