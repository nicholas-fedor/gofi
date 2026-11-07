// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// The page a Plex code is entered at, and the name of a Plex server.
const (
	// LinkPage is where the user enters the code of a link PIN.
	LinkPage = "https://plex.tv/link"
	// Name names Plex servers: on the first run's button and in the add source menu, and as the
	// name of a server added.
	Name = "Plex"
)

// The failures of a Plex sign-in that the frontends tell apart.
var (
	// ErrSeveralServers is returned when the account has several servers and no name picks one.
	ErrSeveralServers = signin.Failure("the Plex account has several servers", signin.ErrSeveralChoices)
	// ErrSignedOut is returned when plex.tv stops accepting gofi's sign-in, such as after the
	// user removed gofi from the account's authorized devices. It matches [source.ErrSignIn].
	ErrSignedOut = fmt.Errorf("%w: signed out of plex.tv", source.ErrSignIn)
)
