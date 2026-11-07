// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// AddSourceMsg asks for the dialog that adds a source of a kind.
type AddSourceMsg struct {
	// Kind is the kind, such as subsonic.
	Kind string
}

// EditSourceMsg asks for the Edit dialog of a source.
type EditSourceMsg struct {
	// Kind is the source's kind.
	Kind string
	// Source is the source, with its address and user as its card shows them.
	Source signin.Source
}

// SignInSourceMsg asks for the dialog that signs in to a source again.
type SignInSourceMsg struct {
	// Kind is the source's kind.
	Kind string
	// Source is the source, with its address and user as its card shows them.
	Source signin.Source
}

// LibrarySettingsMsg asks the TUI to open the Settings view on its Library section, where the
// music folders live, as the local files' Edit button does.
type LibrarySettingsMsg struct{}

// RefreshMsg asks the TUI to refresh the active source and list it again, as ctrl+r does, such as
// after the source was signed in to again.
type RefreshMsg struct{}
