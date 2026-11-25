// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen

// KeptFrame reports whether the last update kept the frame it drew, which View then renders rather
// than drawing it again.
//
// The screen's external tests read it through the rig's model.
//
// Parameters:
//   - m: the model.
//
// Returns:
//   - bool: whether a frame is kept.
func KeptFrame(m *Model) bool {
	return m.drawn != nil
}
