// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package library has what the TUI's tests list on the Albums, Artists, Tracks, and Search boards:
//   - the albums of the Albums boards with the browser that serves them.
//   - the album of the album detail board.
//   - the artists and the tracks.
//   - the sources a search asks, with what each finds.
//
// [WithCapabilities] builds a source over these fakes, with the capabilities each fake declares by
// its methods.
package library
