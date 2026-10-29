// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
)

// TestChoose covers picking the server to add:
//   - The only one with no name.
//   - The named one in any case, shared or owned.
//   - Refusing an account with none.
//   - Refusing several with no name, naming the servers.
//   - Refusing a name no server has, naming the servers.
func TestChoose(t *testing.T) {
	t.Parallel()

	den := Resource{Name: "Den", Owned: true}
	friend := Resource{Name: "Friend", Owned: false}

	// tests lists each choice and what it picks or the error it wraps.
	tests := []struct {
		// wantErr is the error the choice wraps, or nil.
		wantErr error
		// name names the case.
		name string
		// server is the name asked for.
		server string
		// wantMessage is the refusal's message, or "" to leave it unchecked.
		wantMessage string
		// servers are the account's servers.
		servers []Resource
		// want is the server picked.
		want Resource
	}{
		{name: "only server", servers: []Resource{den}, want: den},
		{name: "named in any case", servers: []Resource{den, friend}, server: "friend", want: friend},
		{name: "none", servers: nil, server: "Den", wantErr: ErrNoServer, wantMessage: "the Plex account has no server"},
		{
			name: "several", servers: []Resource{den, friend}, wantErr: plexkind.ErrSeveralServers,
			wantMessage: "the Plex account has several servers: Den, Friend",
		},
		{
			name: "unknown name", servers: []Resource{den, friend}, server: "Attic", wantErr: ErrNoServer,
			wantMessage: `the Plex account has no server "Attic": the servers are Den, Friend`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Choose(tt.servers, tt.server)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, tt.wantMessage, err.Error())

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
