// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package prompt asks questions on the terminal and reads the answers, which a script can also pipe
// in.
//
// Each wait for an answer ends with its context, so ctrl+c ends a gofi that waits for one. The
// terminal then shows what is typed again.
package prompt
