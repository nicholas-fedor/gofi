// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// fakePlayer records the play and add commands it receives.
type fakePlayer struct {
	// Player panics on the calls Browse never makes.
	view.Player

	// err fails every call when set.
	err error
	// played records the items of each Play call.
	played [][]playback.Item
	// added records the items of each Add call.
	added [][]playback.Item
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

// The fakes stand in for the controller and the lineup.
var (
	_ view.Player  = (*fakePlayer)(nil)
	_ view.Catalog = (*fakeLineup)(nil)
)

// Play records the call.
func (f *fakePlayer) Play(_ context.Context, items []playback.Item, start int) error {
	f.played = append(f.played, items)
	f.starts = append(f.starts, start)

	return f.err
}

// Add records the call.
func (f *fakePlayer) Add(_ context.Context, items []playback.Item) error {
	f.added = append(f.added, items)

	return f.err
}

// Generation returns the test's context in generation 1.
func (f *fakeLineup) Generation() (context.Context, uint64) {
	return f.ctx, 1
}

// Report records a report.
func (f *fakeLineup) Report(_ uint64, key string, err error) {
	f.keys = append(f.keys, key)
	f.errs = append(f.errs, err)
}

// runtimeOf returns the runtime of Browse that drives player, reads the time from now and
// reports to lineup. Its calls turn a failure into a failMsg.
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
