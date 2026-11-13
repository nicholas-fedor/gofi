// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Controls is the part of the playback controller the TUI drives: the playback keys, and the
// queue edits of the Queue view.
type Controls interface {
	panelview.Player

	Play(ctx context.Context, items []queue.Item, start int) error
	Add(ctx context.Context, items []queue.Item) error
	Toggle(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, pos time.Duration) error
	SetVolume(ctx context.Context, volume float64) error
	SetRepeat(ctx context.Context, mode queue.Repeat) error
	SetShuffle(ctx context.Context, on bool) error
}
