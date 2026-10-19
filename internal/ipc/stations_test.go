// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// TestClientStations covers radio.add, radio.import and radio.remove crossing the socket: the
// station and every detail the user gave or radio-browser lists, and the playlist's stations in
// order, reach the keeper as the client sent them, the results come back, and a refusal is the
// client's mistake with the keeper's own message.
func TestClientStations(t *testing.T) {
	t.Parallel()

	client, keeper := newKeeperClient(t)
	ctx := t.Context()
	details := stations.Details{
		Genre: "Ambient / downtempo", Country: "us", Codec: "MP3", Homepage: "https://somafm.com/groovesalad/",
		UUID: "960e57c5-0601-11e8-ae97-52543be04c81", Kbps: 128, Variable: true,
	}
	entries := []stations.Entry{
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
		{Name: "FIP", URL: "https://icecast.radiofrance.fr/fip-midfi.mp3"},
	}

	keeper.EXPECT().AddStation(mock.Anything, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3", details).
		Return(stations.Station{Name: "Groove Salad"}, nil).Once()
	keeper.EXPECT().AddStation(mock.Anything, "a", "ftp://radio.example/a", stations.Details{Genre: "", Country: ""}).
		Return(stations.Station{}, stations.ErrBadURL).Once()
	keeper.EXPECT().AddStation(mock.Anything, "b", "https://radio.example/b", stations.Details{UUID: "x"}).
		Return(stations.Station{}, stations.ErrBadDetails).Once()
	keeper.EXPECT().ImportStations(mock.Anything, entries).Return(stations.Tally{Added: 1, Skipped: 1}, nil).Once()
	keeper.EXPECT().ImportStations(mock.Anything, []stations.Entry{}).Return(stations.Tally{}, errRefused).Once()
	keeper.EXPECT().RemoveStation(mock.Anything, "Drone Zone").Return(nil).Once()
	keeper.EXPECT().RemoveStation(mock.Anything, "nope").Return(stations.ErrNoStation).Once()

	name, err := client.AddStation(ctx, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3", details)
	require.NoError(t, err)
	assert.Equal(t, "Groove Salad", name, "the name the station was added under")

	_, err = client.AddStation(ctx, "a", "ftp://radio.example/a", stations.Details{Genre: "", Country: ""})
	assert.Equal(t, &Error{Message: stations.ErrBadURL.Error(), Code: CodeInvalidParams}, err)

	_, err = client.AddStation(ctx, "b", "https://radio.example/b", stations.Details{UUID: "x"})
	assert.Equal(t, &Error{Message: stations.ErrBadDetails.Error(), Code: CodeInvalidParams}, err)

	tally, err := client.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, stations.Tally{Added: 1, Skipped: 1}, tally)

	_, err = client.ImportStations(ctx, nil)
	assert.Equal(t, &Error{Message: "import stations: refused", Code: CodeFailed}, err)

	require.NoError(t, client.RemoveStation(ctx, "Drone Zone"))
	assert.Equal(t, &Error{Message: stations.ErrNoStation.Error(), Code: CodeInvalidParams},
		client.RemoveStation(ctx, "nope"))
}

// TestStationsInvalidParams covers radio requests whose params do not decode, which the server
// refuses without reaching the keeper.
func TestStationsInvalidParams(t *testing.T) {
	t.Parallel()

	replies := exchange(t, serveMocks(t),
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":11}}`,
		`{"jsonrpc":"2.0","id":2,"method":"radio.add","params":{"name":1}}`,
		`{"jsonrpc":"2.0","id":3,"method":"radio.import","params":{"entries":"x"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"source.search","params":[]}`,
	)

	require.Len(t, replies, 4)

	for _, reply := range replies[1:] {
		assert.Contains(t, reply, `"code":-32602`)
	}
}
