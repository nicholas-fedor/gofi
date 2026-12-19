// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package motion is the clock of the TUI's animations. It asks for frames only while an animation
// runs, fewer while the terminal is unfocused, and none while ui.motion is off, when every
// animation is at its end.
package motion
