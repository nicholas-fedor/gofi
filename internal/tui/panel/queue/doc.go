// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package queue is the Queue view:
//   - the queue in play order, with the playing entry marked.
//   - a cursor that keeps to its entry while the queue changes.
//   - the keys and clicks that play, remove, move, clear and shuffle its entries through the
//     playback controller.
//   - the toolbar in the panel's top border.
//
// It keeps no copy of the queue. Every draw, key and click reads the playback state it is
// handed. The cursor and its keys are a [table.QueueCursor], as in the Up next panel of wide
// windows.
package queue
