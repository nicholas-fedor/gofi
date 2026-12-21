// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package rig runs the whole TUI for tests, through the tui package's exported API.
//
// A [Rig] builds the TUI with [tui.New] over a session in the test's temporary directory, the fakes
// the test gives it, and a mock playback controller.
//
// A test drives it with window sizes, keys, mouse events, and any other message. It reads the frame
// the TUI draws as plain text or with its styles, and reads the window title and the mouse mode
// from the TUI's view.
//
// It is the only test code that depends on the TUI's root model, and the tests built on it need no
// change when the model changes. It imports the tui package, so the tests that use it live in
// external test packages. Production code never imports it.
package rig
