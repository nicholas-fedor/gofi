// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// The sign-in methods of a Plex server, the field that names its server, the page a code is
// entered at, and the name of one.
const (
	// MethodCode signs in with a short code the user enters at [LinkPage].
	MethodCode = "code"
	// MethodLink signs in with a link the user opens to approve gofi.
	MethodLink = "link"
	// FieldServer is the name of the server to add, given as text, or "" to offer the account's.
	FieldServer = "server"
	// LinkPage is where the user enters the code of a link PIN.
	LinkPage = "https://plex.tv/link"
	// Name names Plex servers: on the first run's button and in the add source menu, and as the
	// name of a server added.
	Name = "Plex"
)

// The failures of a Plex sign-in that the frontends tell apart.
var (
	// ErrSeveralServers is returned when the account has several servers and no name picks one.
	ErrSeveralServers = errors.New("the Plex account has several servers")
	// ErrSignedOut is returned when plex.tv no longer accepts gofi's sign-in, such as after the
	// user removed gofi from the account's authorized devices. It matches [source.ErrSignIn].
	ErrSignedOut = fmt.Errorf("%w: signed out of plex.tv", source.ErrSignIn)
)
