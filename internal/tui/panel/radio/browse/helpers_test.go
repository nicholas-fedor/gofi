// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// fakePlayer records the play and add commands it receives.
type fakePlayer struct {
	// Player panics on the calls Browse never makes.
	view.Player

	// err fails every call when set.
	err error
	// played records the items of each Play call.
	played [][]queue.Item
	// added records the items of each Add call.
	added [][]queue.Item
	// starts records the start of each Play call.
	starts []int
}

// fakeLineup records the failures Browse reports.
type fakeLineup struct {
	// Catalog panics on the calls Browse never makes.
	view.Catalog

	// ctx is the generation's context.
	ctx context.Context //nolint:containedctx // The generation's context is the test's.
	// keys records the source of each report.
	keys []string
	// errs records the failure of each report.
	errs []error
}

// failMsg delivers a call that failed.
type failMsg struct {
	// err is the failure.
	err error
}

// errRadio is the failure the fakes report.
var errRadio = errors.New("browse fake failed")

// The fakes are the test's controller and lineup.
var (
	_ view.Player  = (*fakePlayer)(nil)
	_ view.Catalog = (*fakeLineup)(nil)
)

// Play records the call.
//
// Parameters:
//   - items: the items to play.
//   - start: the index of the first item to play.
//
// Returns:
//   - error: the failure set, or nil.
func (f *fakePlayer) Play(_ context.Context, items []queue.Item, start int) error {
	f.played = append(f.played, items)
	f.starts = append(f.starts, start)

	return f.err
}

// Add records the call.
//
// Parameters:
//   - items: the items to add.
//
// Returns:
//   - error: the failure set, or nil.
func (f *fakePlayer) Add(_ context.Context, items []queue.Item) error {
	f.added = append(f.added, items)

	return f.err
}

// Generation returns the test's context in generation 1.
//
// Returns:
//   - context.Context: the test's context.
//   - uint64: always 1.
func (f *fakeLineup) Generation() (context.Context, uint64) {
	return f.ctx, 1
}

// Report records a report.
//
// Parameters:
//   - key: the source's key.
//   - err: the failure, or nil.
func (f *fakeLineup) Report(_ uint64, key string, err error) {
	f.keys = append(f.keys, key)
	f.errs = append(f.errs, err)
}

// runtimeOf returns the runtime of Browse that drives player, reads the time from now, reports to
// lineup, and turns a failure of its calls into a failMsg.
//
// Parameters:
//   - t: the test.
//   - player: the player.
//   - now: tells the time.
//   - lineup: the lineup.
//
// Returns:
//   - *view.Runtime: the runtime.
func runtimeOf(t *testing.T, player view.Player, now func() time.Time, lineup view.Catalog) *view.Runtime {
	t.Helper()

	return &view.Runtime{
		Ctx: t.Context(), Run: designtest.Run(t), Player: player, Lineup: lineup, Favorites: nil,
		Call: func(fn func(ctx context.Context) error) tea.Cmd {
			return func() tea.Msg {
				if err := fn(t.Context()); err != nil {
					return failMsg{err: err}
				}

				return nil
			}
		},
		Load: nil, State: nil, Gone: nil, Now: now,
	}
}

// asks runs a command and the commands of the batches it returns, and returns what they deliver.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages, in order.
func asks(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var all []tea.Msg

		for _, each := range batch {
			all = append(all, asks(each)...)
		}

		return all
	}

	return []tea.Msg{msg}
}
