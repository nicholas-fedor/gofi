// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory/directorytest"
	radioflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/radio"
)

// fipDetails are what radio-browser lists of FIP, as a pick adds it.
var fipDetails = stations.Details{
	Genre: "jazz / eclectic", Country: "FR", Codec: "AAC", Homepage: "https://www.radiofrance.fr/fip",
	UUID: directorytest.FIP, Kbps: 192, Variable: false,
}

// TestAddStation covers adding stations with and without a genre and a country while no gofi
// runs, and a duplicate and a bad country refused.
func TestAddStation(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addStation(ctx, &out, data, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3",
		&radioflags.AddFlags{Genre: "Ambient / downtempo", Country: "us"}))
	assert.Equal(t, "Added Groove Salad.\n", out.String())

	require.NoError(t, addStation(ctx, &out, data, "a", "http://radio.example/a", &radioflags.AddFlags{}))
	require.ErrorIs(t, addStation(ctx, &out, data, "a", "http://radio.example/a", &radioflags.AddFlags{}),
		stations.ErrExists)
	require.ErrorIs(t, addStation(ctx, &out, data, "b", "http://radio.example/b",
		&radioflags.AddFlags{Country: "USA"}), stations.ErrBadCountry)

	groove, err := stations.Find(ctx, openSession(t, data).Store, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "Ambient / downtempo", groove.Genre)
	assert.Equal(t, "US", groove.Country)
}

// TestAddStationWithInstance covers radio add while gofi runs: the running gofi adds the
// station, and a refusal of the running gofi reads as its own message.
func TestAddStationWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()
	details := stations.Details{Genre: "Ambient / downtempo", Country: "us"}

	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().AddStation(mock.Anything, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3", details).
		Return(stations.Station{Name: "Groove Salad"}, nil).Once()
	keeper.EXPECT().AddStation(mock.Anything, "a", "http://radio.example/a", stations.Details{}).
		Return(stations.Station{}, stations.ErrExists).Once()

	ipctest.Serve(t, data, keeper)

	var out bytes.Buffer

	require.NoError(t, addStation(ctx, &out, data, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3",
		&radioflags.AddFlags{Genre: "Ambient / downtempo", Country: "us"}))
	assert.Equal(t, "Added Groove Salad.\n", out.String())

	err := addStation(ctx, &out, data, "a", "http://radio.example/a", &radioflags.AddFlags{})
	require.Error(t, err)
	assert.Equal(t, stations.ErrExists.Error(), err.Error())
}

// TestAddPickedAlone covers picking stations from a search while no gofi runs: the command adds
// each to the database itself with what the directory lists, under the directory's name or the
// one the user gave, with the user's genre and country in place of the listed ones, and a name
// taken is refused.
func TestAddPickedAlone(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()
	finder, _ := fakeFinder(t)

	var out bytes.Buffer

	require.NoError(t, searchStations(ctx, &out, finder, "", searchDefaults()))

	out.Reset()
	require.NoError(t, addPicked(ctx, &out, finder, data, "", &radioflags.AddFlags{FromBrowser: "56f6bfc1"}))
	assert.Equal(t, "Added FIP.\n", out.String())

	require.NoError(t, addPicked(ctx, &out, finder, data, " Groove Salad ", &radioflags.AddFlags{
		FromBrowser: directorytest.GrooveSalad, Genre: "Ambient / downtempo", Country: "ca",
	}))

	err := addPicked(ctx, &out, finder, data, "", &radioflags.AddFlags{FromBrowser: "56f6bfc1"})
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
	assert.Equal(t, directorytest.FIP, fip.UUID)

	groove, err := stations.Find(ctx, sess.Store, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "https://ice.somafm.com/groovesalad-128-mp3", groove.URL, "the resolved stream")
	assert.Equal(t, "Ambient / downtempo", groove.Genre)
	assert.Equal(t, "CA", groove.Country)
	assert.Equal(t, directorytest.GrooveSalad, groove.UUID)
}

// TestAddPickedRefusals covers an ID no search names and a station the directory does not list,
// which add nothing.
func TestAddPickedRefusals(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	finder, _ := fakeFinder(t)

	var out bytes.Buffer

	err := addPicked(t.Context(), &out, finder, data, "", &radioflags.AddFlags{FromBrowser: "56f6bfc1"})
	require.ErrorIs(t, err, directory.ErrUnknownID)

	err = addPicked(t.Context(), &out, finder, data, "",
		&radioflags.AddFlags{FromBrowser: "00000000-0000-4000-8000-000000000000"})
	require.ErrorIs(t, err, directory.ErrNotFound)
	assert.Contains(t, listed(t, data), "No stations yet", "nothing is added")
}

// TestAddPickedWithInstance covers picking a station while gofi runs: the command asks the
// directory itself and the running gofi adds the station with every listed detail, and a
// refusal of the running gofi reads as its own message.
func TestAddPickedWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	finder, _ := fakeFinder(t)

	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().AddStation(mock.Anything, "FIP", "https://icecast.radiofrance.fr/fip-hifi.aac", fipDetails).
		Return(stations.Station{Name: "FIP"}, nil).Once()
	keeper.EXPECT().AddStation(mock.Anything, "Mine", "https://icecast.radiofrance.fr/fip-hifi.aac", fipDetails).
		Return(stations.Station{}, stations.ErrExists).Once()

	ipctest.Serve(t, data, keeper)

	var out bytes.Buffer

	require.NoError(t, addPicked(t.Context(), &out, finder, data, "", &radioflags.AddFlags{FromBrowser: directorytest.FIP}))
	assert.Equal(t, "Added FIP.\n", out.String())

	err := addPicked(t.Context(), &out, finder, data, "Mine", &radioflags.AddFlags{FromBrowser: directorytest.FIP})
	require.Error(t, err)
	assert.Equal(t, stations.ErrExists.Error(), err.Error())
}
