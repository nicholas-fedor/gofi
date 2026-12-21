// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package choose

import (
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// State is the options an approval offers to choose from, such as the servers of a Plex account,
// with the one chosen.
//
// A State holds no lock, so only the update loop may use it.
type State struct {
	// pick records the option chosen, or is nil while no options are offered.
	pick func(index int) error
	// options are the options to choose from, or nil while none show.
	options []string
	// chosen is the place of the option chosen among the options.
	chosen int
}

// Answer is what a key or a click on the options asks of the dialog.
type Answer int

// The answers.
const (
	// waits asks nothing.
	waits Answer = iota + 1
	// Picks asks for the add of the option chosen.
	Picks
	// Closes asks for the dialog to close.
	Closes
)

// ChoiceButtons is how many buttons follow the options. The buttons are Cancel and Add source.
const ChoiceButtons = 2

// Chosen returns the place of the option chosen.
//
// Returns:
//   - int: the place among the options.
func (s *State) Chosen() int {
	return s.chosen
}

// Clear drops the options and the choice they offer.
func (s *State) Clear() {
	s.options, s.pick = nil, nil
}

// Count returns how many options show.
//
// Returns:
//   - int: the count.
func (s *State) Count() int {
	return len(s.options)
}

// Key handles a key press while the options show.
//
// The focus keys choose the option they move the focus to. Enter presses the control in focus, and
// esc closes the dialog.
//
// Parameters:
//   - key: the key press.
//   - focus: the dialog's focus over the options and the buttons that follow them.
//
// Returns:
//   - Answer: what the key asks of the dialog.
func (s *State) Key(key string, focus *form.Focus) Answer {
	switch {
	case key == keymap.Esc:
		return Closes
	case key == keymap.Enter:
		return s.Press(focus)
	case focus.Move(key):
		if focus.At < len(s.options) {
			s.chosen = focus.At
		}

		return waits
	default:
		return waits
	}
}

// Offer takes the options an approval offers and chooses the first.
//
// An approval that offers one option lists none, since that option is chosen at once.
//
// Parameters:
//   - choose: the options and how the choice is recorded.
//
// Returns:
//   - bool: whether the options are listed to choose from.
func (s *State) Offer(choose signin.Choose) bool {
	s.pick, s.chosen = choose.Pick, 0

	if len(choose.Options) == 1 {
		return false
	}

	s.options = choose.Options

	return true
}

// Pick records the option at a place as the one chosen.
//
// Parameters:
//   - at: the option's place among the options.
//
// Returns:
//   - error: why the choice was refused, or nil.
func (s *State) Pick(at int) error {
	return s.pick(at)
}

// Press presses the control in focus while the options show. An option or Add source asks for the
// add of the option chosen, and Cancel closes the dialog.
//
// Parameters:
//   - focus: the dialog's focus over the options and the buttons that follow them.
//
// Returns:
//   - Answer: what the press asks of the dialog.
func (s *State) Press(focus *form.Focus) Answer {
	switch at := focus.At; {
	case at < len(s.options):
		s.chosen = at

		return Picks
	case at == len(s.options):
		return Closes
	default:
		return Picks
	}
}

// Showing reports whether the options show in place of the code.
//
// Returns:
//   - bool: whether they show.
func (s *State) Showing() bool {
	return s.options != nil
}
