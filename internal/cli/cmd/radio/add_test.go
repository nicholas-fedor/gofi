// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/directorytest"
	radioflags "github.com/nicholas-fedor/gofi/internal/cli/flags/radio"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// fipDetails are what radio-browser lists of FIP, as a pick adds it.
var fipDetails = stations.Details{
	Genre: "jazz / eclectic", Country: "FR", Codec: "AAC", Homepage: "https://www.radiofrance.fr/fip",
	UUID: directorytest.FIP, Kbps: 192, Variable: false,
}

// TestAddStation covers adding stations with and without a genre, a country and a logo while no
// gofi runs, and a duplicate, a bad country and a bad logo refused.
func TestAddStation(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addStation(ctx, &out, data, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3",
		&radioflags.AddFlags{Genre: "Ambient / downtempo", Country: "us", Logo: "https://somafm.com/logo.png"}))
	assert.Equal(t, "Added Groove Salad.\n", out.String())

	require.NoError(t, addStation(ctx, &out, data, "a", "http://radio.example/a", &radioflags.AddFlags{}))
	require.ErrorIs(t, addStation(ctx, &out, data, "a", "http://radio.example/a", &radioflags.AddFlags{}),
		stations.ErrExists)
	require.Error(t, addStation(ctx, &out, data, "c", "http://radio.example/c", &radioflags.AddFlags{Logo: "logo.png"}))
	require.EqualError(t, addStation(ctx, &out, data, "b", "http://radio.example/b", &radioflags.AddFlags{Country: "USA"}), "country codes must be two letters, such as US: \"USA\"")

	groove, err := stations.Find(ctx, openSession(t, data).Store, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "Ambient / downtempo", groove.Genre)
	assert.Equal(t, "US", groove.Country)
	assert.Equal(t, "https://somafm.com/logo.png", groove.Logo)
}

// TestAddStationWithInstance covers radio add while gofi runs. The running gofi adds the station
// with the details the user gave, under the name it reports. A refusal of the running gofi reads
// as its own message.
func TestAddStationWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()
	sess := ipctest.ServeStations(t, data)

	var out bytes.Buffer

	require.NoError(t, addStation(ctx, &out, data, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3",
		&radioflags.AddFlags{Genre: "Ambient / downtempo", Country: "us"}))
	assert.Equal(t, "Added Groove Salad.\n", out.String())

	groove, err := stations.Find(ctx, sess.Store, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "Ambient / downtempo", groove.Genre)
	assert.Equal(t, "US", groove.Country)

	err = addStation(ctx, &out, data, "Groove Salad", "http://radio.example/a", &radioflags.AddFlags{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), stations.ErrExists.Error())
}

// TestAddPickedAlone covers picking stations from a search while no gofi runs. The command adds
// each to the database itself with what the directory lists. It adds each under the directory's
// name or the one the user gave. The user's genre and country replace the listed ones. A name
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
	require.EqualError(t, err, "radio-browser lists no station with that id: 00000000-0000-4000-8000-000000000000")
	assert.Contains(t, listed(t, data), "No stations yet", "nothing is added")
}

// TestAddPickedWithInstance covers picking a station while gofi runs. The command queries the
// directory itself, and the running gofi adds the station with every listed detail. A refusal of
// the running gofi reads as its own message.
func TestAddPickedWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	finder, _ := fakeFinder(t)

	sess := ipctest.ServeStations(t, data)

	var out bytes.Buffer

	require.NoError(t, addPicked(t.Context(), &out, finder, data, "", &radioflags.AddFlags{FromBrowser: directorytest.FIP}))
	assert.Equal(t, "Added FIP.\n", out.String())

	fip, err := stations.Find(t.Context(), sess.Store, "FIP")
	require.NoError(t, err)
	assert.Equal(t, fipDetails.UUID, fip.UUID)
	assert.Equal(t, fipDetails.Kbps, fip.Kbps)

	err = addPicked(t.Context(), &out, finder, data, "", &radioflags.AddFlags{FromBrowser: directorytest.FIP})
	require.Error(t, err)
	assert.Contains(t, err.Error(), stations.ErrExists.Error())
}
