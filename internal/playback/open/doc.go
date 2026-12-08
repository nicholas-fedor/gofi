// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package open opens the controller's items. It looks each item's source up in the source
// registry and opens its stream. Then it decodes the stream by its codec. A track that cannot
// seek in place opens again partway through, with the frames before the offset decoded and
// dropped and its read-ahead filled before it plays. A live stream redials when its connection
// ends.
//
// The package also provides what the playback controller keeps of its opens:
//   - [Jobs] runs each open and the reopen of each seek on a goroutine of its own.
//   - [Tracks] keeps the loaded tracks.
//   - [Streams] keeps what each live stream said about itself.
//
// Only the controller's goroutine uses them.
package open
