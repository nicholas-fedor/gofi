// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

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

// Failure is a failure a kind's dialogs word in their own copy, from its boards.
type Failure struct {
	// Is is the failure, matched as [errors.Is] matches it.
	Is error
	// Text is the status line.
	Text string
	// Keeps reports whether a pasted address that fails so keeps the wait, as one from another
	// sign-in does, rather than stopping the sign-in.
	Keeps bool
}
