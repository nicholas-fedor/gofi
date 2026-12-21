// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package terminal runs a bubbletea model on a terminal.
//
// [Run] runs it on gofi's own, and [Host] on each terminal that attaches to gofi serve, one at a
// time. A model that opens again as it was left runs in a new program on each terminal, and a
// router passes it the results of its commands that arrive between terminals.
package terminal
