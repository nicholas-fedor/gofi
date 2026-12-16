// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"errors"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Header is the lines a kind's add form shows above its fields, from its board: a note at the
// top, then a value the user needs, such as an address to register, after its label.
type Header struct {
	// Note is the line at the top, in text-dim.
	Note string
	// Label names the value, in text-muted, before it.
	Label string
	// Value is what the line gives, in text.
	Value string
}

// Intro is the line a kind's add form shows above its fields, from its board, which shows the page
// where the user finds what goes in the fields.
type Intro struct {
	// Lead comes before the page.
	Lead string
	// Page is the page, as the line names it.
	Page string
	// After follows the page, or is "".
	After string
}

// Paste is how a method whose sign-in waits for the browser to come back shows its wait, from
// its board: the page the user approves the sign-in on, then the field the address the browser
// ended on is pasted in, which approves it too.
type Paste struct {
	// Page is the page the user approves the sign-in on, as the wait names it.
	Page string
	// After follows the page on its line.
	After string
	// Label labels the field the address is pasted in.
	Label string
}

// Page is how a method whose sign-in waits for the user to allow gofi on a page shows its wait,
// from its board: the page, then the status line, with Copy link and Cancel.
type Page struct {
	// Page is the page where the user allows gofi, as the wait names it.
	Page string
	// After follows the page on its line.
	After string
	// Failures are the failures of the wait the dialog words in its own copy, in the order they
	// are matched. Any other failure reads as [status.Failed] words it.
	Failures Failures
}

// Failures are the failures a dialog words in its own copy, in the order they are matched.
type Failures []Failure

// Failure is a failure a kind's dialogs word in their own copy, from its boards.
type Failure struct {
	// Is marks the failure, matched as [errors.Is] matches an error.
	Is error
	// Text is the status line.
	Text string
	// Keeps reports whether a pasted address that fails so keeps the wait, as one from another
	// sign-in does. A pasted address that fails any other way stops the sign-in.
	Keeps bool
}

// Keeps reports whether a pasted address that fails with err keeps the wait, as one from another
// sign-in does.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether it does.
func (f Failures) Keeps(err error) bool {
	return slices.ContainsFunc(f, func(known Failure) bool {
		return known.Keeps && errors.Is(err, known.Is)
	})
}

// Word returns the status line of a failure, in the dialog's own words for the failures it tells
// apart, or as [status.Failed] words it.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func (f Failures) Word(err error) form.Status {
	for _, known := range f {
		if errors.Is(err, known.Is) {
			return form.Status{Text: known.Text, Tone: form.ToneFailed}
		}
	}

	return status.Failed(err)
}
