// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"context"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Settings reads and stores the equalizer's settings.
type Settings interface {
	settings.Reader
	settings.Setter
}

// writer stores the dialog's settings in the order the dialog made them.
//
// The writes run outside the update loop, each in a command of its own, and one that started before
// a later one already stored nothing, so the last setting the dialog made is the one kept.
type writer struct {
	// cfg holds the settings.
	cfg Settings
	// made counts the settings the dialog made, which only the update loop changes.
	made uint64
	// stored is the count of the last setting stored.
	stored uint64
	// mu guards stored and orders the writes.
	mu sync.Mutex
}

// writtenMsg delivers the outcome of a write, whether the dialog still shows or not.
type writtenMsg struct {
	// err is the failure, or nil.
	err error
}

// newWriter returns a writer over the settings.
//
// Parameters:
//   - cfg: the settings.
//
// Returns:
//   - *writer: the writer.
func newWriter(cfg Settings) *writer {
	return &writer{cfg: cfg, made: 0, stored: 0, mu: sync.Mutex{}}
}

// store writes a setting unless a later one was stored already.
//
// Parameters:
//   - ctx: bounds the write.
//   - count: the setting's count among the settings the dialog made.
//   - set: the setting.
//
// Returns:
//   - error: the failure of the write.
func (w *writer) store(ctx context.Context, count uint64, set equalizer.Setting) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if count < w.stored {
		return nil
	}

	w.stored = count

	return equalizer.Write(ctx, w.cfg, set) //nolint:wrapcheck // The write names the setting that failed.
}

// write returns the command that stores a setting.
//
// Parameters:
//   - set: the setting.
//
// Returns:
//   - tea.Cmd: the write, which delivers its outcome.
func (d *equalizerDialog) write(set equalizer.Setting) tea.Cmd {
	d.writes.made++

	count, writes := d.writes.made, d.writes

	return d.run(func(ctx context.Context) tea.Msg {
		return writtenMsg{err: writes.store(ctx, count, set)}
	})
}
