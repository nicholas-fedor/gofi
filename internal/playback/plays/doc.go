// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package plays measures playback snapshots for the rules that count plays: the history's and the
// scrobblers'.
//
// An [Observer] turns each snapshot into a [Step] against the one before, with the time the
// position moved that was no seek and the time between the snapshots. The rules themselves stay
// with their packages, since they differ in what a play is and when it counts.
package plays
