// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playback controls what is playing through the queue, the transport state, and the audio
// engine.
//
// One [Controller] goroutine owns all playback state. Callers change it through the controller's
// methods and observe it through immutable [State] snapshots. The queue's items, entries, and play
// order are plain data in package queue, which only the controller's goroutine holds.
package playback
