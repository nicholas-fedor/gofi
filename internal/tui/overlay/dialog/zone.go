// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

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

// EditorZone is a control of the theme editor, such as a field, the appearance choice or a token
// of the list.
//
// A stepper's arrow and a button are zones too. A click on it goes to the theme editor's Press.
type EditorZone struct {
	// Control is the control's place in the editor's focus order.
	Control int
	// Item is the token's place in design order for the list, or the appearance's place in the
	// choice. It is -1 or 1 for a stepper's arrows, and 0 for any other control.
	Item int
}
