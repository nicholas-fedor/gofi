// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Target is what the calls of an account dialog reach for a kind that is no source, such as a
// scrobbling service to link or a station to add.
//
// Each call is a field, which is nil for a call the target makes none of. A dialog over a target
// does not test a sign-in or hand over to the secrets store, since only a source's dialog opens
// again once the store opens.
type Target struct {
	// Done is the ask a call that succeeded makes of the TUI while its dialog shows, such as the
	// ask that reads the scrobbling links again, or nil.
	Done tea.Msg
	// Submit makes the call of the dialog's action with what is in the shown method's fields. It
	// delivers the call's end, which identifies the dialog as [Call] does.
	Submit func(ctx context.Context, call Call, in *signin.Inputs) tea.Msg
	// Begin starts a sign-in with a method whose sign-in waits on the user, such as a code.
	Begin func(ctx context.Context, method string, in *signin.Inputs) (signin.Flow, error)
	// Finish takes the rest of a sign-in Begin started, which waits for the user, and stores it.
	// It delivers the call's end, which identifies the dialog as [Call] does.
	Finish func(ctx context.Context, call Call, flow signin.Flow) tea.Msg
	// Remove asks to remove what the dialog edits. The dialog shows Remove at the left of its
	// buttons while its target removes.
	Remove func() tea.Msg
	// Methods are the rules of the methods the target signs in with or adds through, by the
	// names the kind's methods take. They say which fields are secret and which the action goes
	// on without.
	Methods []signin.Method
}

// Call is one call an account dialog makes through its [Target].
type Call struct {
	// Owner is the dialog that makes the call, which alone takes its end.
	Owner any
	// Method is the sign-in method the dialog shows.
	Method string
	// Gen is the call's number in its dialog.
	Gen uint64
}
