// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

// LineZone is a line of a section's pane the cursor stops on.
type LineZone struct {
	// Stop is the line's place among the lines the cursor stops on.
	Stop int
}

// PillZone is a pill of a choice in a section's pane.
type PillZone struct {
	// Stop is the line's place among the lines the cursor stops on.
	Stop int
	// Pill is the pill's place in the choice.
	Pill int
}

// StepZone is an arrow of a stepper in a section's pane.
type StepZone struct {
	// Stop is the line's place among the lines the cursor stops on.
	Stop int
	// By is -1 for the arrow that lowers the value, or 1 for the one that raises it.
	By int
}

// ButtonZone is a button of a line in a section's pane.
type ButtonZone struct {
	// Stop is the line's place among the lines the cursor stops on.
	Stop int
	// Button is the button's place on the line.
	Button int
}

// PickerZone is a picker in a section's pane, such as Sample rate's or Terminal's.
type PickerZone struct {
	// Stop is the picker's line among the lines the cursor stops on.
	Stop int
}
