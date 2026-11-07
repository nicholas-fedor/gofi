// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// The refusals of [Choose].
var (
	// ErrNoServer is returned when the account has no server, or none with the name asked for.
	ErrNoServer = errors.New("the Plex account has no server")
)

// ErrSeveralServers is returned when the account has several servers and no name picks one. It
// matches [signin.ErrSeveralChoices].
var ErrSeveralServers = signin.Failure("the Plex account has several servers", signin.ErrSeveralChoices)

// Choose picks the server to add from the account's servers, owned or shared. It picks the one
// named name, matched in any case. When name is empty, it picks the only one.
//
// Parameters:
//   - servers: the account's servers, from [Link.Servers].
//   - name: the server's name, or "" for the only one.
//
// Returns:
//   - Resource: the server.
//   - error: [ErrNoServer] for an account with none. [ErrNoServer] with name and the servers'
//     names when none has the name. [ErrSeveralServers] with the servers' names when
//     name is empty and the account has several.
func Choose(servers []Resource, name string) (Resource, error) {
	names := make([]string, 0, len(servers))
	for i := range servers {
		names = append(names, servers[i].Name)
	}

	index := slices.IndexFunc(servers, func(server Resource) bool {
		return strings.EqualFold(server.Name, name)
	})

	switch {
	case len(servers) == 0:
		return Resource{}, ErrNoServer
	case name == "" && len(servers) == 1:
		return servers[0], nil
	case name == "":
		return Resource{}, fmt.Errorf("%w: %s", ErrSeveralServers, strings.Join(names, ", "))
	case index < 0:
		return Resource{}, fmt.Errorf("%w %q: the servers are %s", ErrNoServer, name, strings.Join(names, ", "))
	default:
		return servers[index], nil
	}
}
