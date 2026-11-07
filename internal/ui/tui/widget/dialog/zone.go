// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

// BoxZone is the box of a dialog, which keeps the clicks outside it from the zones under it.
type BoxZone struct{}

// ControlZone is a control of the open dialog, such as a field or a button of Add Navidrome /
// Subsonic. A click on it reaches the dialog's [Dialog.Click].
type ControlZone struct {
	// Index is the control's place in the dialog's focus order.
	Index int
}

// BeneathZone is a control of the dialog that shows beneath the others, such as a button of the
// first run's Welcome dialog. A click on it reaches that dialog's [Dialog.Click] while no other
// dialog shows over it.
type BeneathZone struct {
	// Index is the control's place in the dialog's focus order.
	Index int
}
