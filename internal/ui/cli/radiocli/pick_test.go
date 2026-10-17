// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser/browsertest"
)

// fipDetails are what radio-browser lists of FIP, as a pick adds it.
var fipDetails = stations.Details{
	Genre: "jazz / eclectic", Country: "FR", Codec: "AAC", Homepage: "https://www.radiofrance.fr/fip",
	UUID: browsertest.FIP, Kbps: 192, Variable: false,
}

// TestPickAlone covers picking stations from a search while no gofi runs: the command adds each
// to the database itself with what the directory lists, under the directory's name or the one
// the user gave, with the user's genre and country in place of the listed ones, and a name taken
// is refused.
func TestPickAlone(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()
	finder, _ := newFinder(t)

	var out bytes.Buffer

	require.NoError(t, finder.Search(ctx, &out, request("")))

	out.Reset()
	require.NoError(t, finder.Add(ctx, &out, data, &Pick{ID: "56f6bfc1", Name: "", Genre: "", Country: ""}))
	assert.Equal(t, "Added FIP.\n", out.String())

	require.NoError(t, finder.Add(ctx, &out, data, &Pick{
		ID: browsertest.GrooveSalad, Name: " Groove Salad ", Genre: "Ambient / downtempo", Country: "ca",
	}))

	err := finder.Add(ctx, &out, data, &Pick{ID: "56f6bfc1", Name: "", Genre: "", Country: ""})
	require.ErrorIs(t, err, stations.ErrExists)

	sess := openSession(t, data)

	fip, err := stations.Find(ctx, sess.Store, "FIP")
	require.NoError(t, err)
	assert.Equal(t, "https://icecast.radiofrance.fr/fip-hifi.aac", fip.URL, "the URL it was added with, unresolved")
	assert.Equal(t, fipDetails.Genre, fip.Genre)
	assert.Equal(t, "FR", fip.Country)
	assert.Equal(t, "AAC", fip.Codec)
	assert.Equal(t, 192, fip.Kbps)
	assert.Equal(t, fipDetails.Homepage, fip.Homepage)
	assert.Equal(t, browsertest.FIP, fip.UUID)

	groove, err := stations.Find(ctx, sess.Store, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "https://ice.somafm.com/groovesalad-128-mp3", groove.URL, "the resolved stream")
	assert.Equal(t, "Ambient / downtempo", groove.Genre)
	assert.Equal(t, "CA", groove.Country)
	assert.Equal(t, browsertest.GrooveSalad, groove.UUID)
}

// TestPickRefusals covers an ID no search names and a station the directory does not list,
// which add nothing.
func TestPickRefusals(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	finder, _ := newFinder(t)

	var out bytes.Buffer

	err := finder.Add(t.Context(), &out, data, &Pick{ID: "56f6bfc1", Name: "", Genre: "", Country: ""})
	require.ErrorIs(t, err, ErrUnknownID)

	err = finder.Add(t.Context(), &out, data, &Pick{
		ID: "00000000-0000-4000-8000-000000000000", Name: "", Genre: "", Country: "",
	})
	require.ErrorIs(t, err, browser.ErrNotFound)
	assert.Contains(t, listed(t, data), "No stations yet", "nothing is added")
}

// TestPickWithInstance covers picking a station while gofi runs: the command asks the directory
// itself and the running gofi adds the station with every listed detail, and a refusal of the
// running gofi reads as its own message.
func TestPickWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	finder, _ := newFinder(t)

	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().AddStation(mock.Anything, "FIP", "https://icecast.radiofrance.fr/fip-hifi.aac", fipDetails).
		Return(stations.Station{Name: "FIP"}, nil).Once()
	keeper.EXPECT().AddStation(mock.Anything, "Mine", "https://icecast.radiofrance.fr/fip-hifi.aac", fipDetails).
		Return(stations.Station{}, stations.ErrExists).Once()

	ipctest.Serve(t, data, keeper)

	var out bytes.Buffer

	require.NoError(t, finder.Add(t.Context(), &out, data, &Pick{ID: browsertest.FIP, Name: "", Genre: "", Country: ""}))
	assert.Equal(t, "Added FIP.\n", out.String())

	err := finder.Add(t.Context(), &out, data, &Pick{ID: browsertest.FIP, Name: "Mine", Genre: "", Country: ""})
	require.Error(t, err)
	assert.Equal(t, stations.ErrExists.Error(), err.Error())
}
