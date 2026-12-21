// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package header draws gofi's name and the breadcrumb, the search box, and the help hint in the
// title bar above the main panel.
//
// It draws the values it is given and keeps no state. It marks the box and the hint with its own
// zone tags, and the open box's scope with the tag its caller gives it.
package header
