// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package live turns what comes to the TUI from outside it into the program's messages. That is the
// playback snapshots, each change of the settings, each listing of the source registry, and each
// change made outside the TUI, such as by a gofi command.
//
// [Follow] forwards them while a program runs, and the TUI takes in each message it sends.
package live
