// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package app is the composition root.
//
// Run sets up the signals, the root context, and the exit code, and runs the command tree. The rest
// of the package only constructs. It calls each package's constructor in order and hands the
// results to the packages that need them.
//
// The last is the TUI, which runs until the user quits. gofi serve runs the same player with
// nothing in front of it until it is stopped.
package app
