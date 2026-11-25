// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// radioRig is the whole TUI at 120x36 with the mouse on, showing the Radio view's board stations.
//
// Its station editor, directory and noter record what they are asked.
type radioRig struct {
	*rig.Rig

	// editor records the stations the dialogs and Browse add, change and remove.
	editor *radiotest.Stations
	// dir is the directory Browse asks.
	dir *radiotest.Directory
	// noter records the stations played from Browse.
	noter *radiotest.Noter
	// lister lists the Radio view's stations.
	lister *stationLister
}

// stationLister serves the Radio view's stations from memory, as the stations library lists them.
type stationLister struct {
	// listed are the stations it lists.
	listed []stations.Station
}

// The lister stands in for the stations library the Radio view lists.
var _ radio.StationLister = (*stationLister)(nil)

// Stations returns the stations.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
//   - []stations.Station: the stations.
//   - error: nil.
func (f *stationLister) Stations(context.Context) ([]stations.Station, error) {
	return slices.Clone(f.listed), nil
}

// add appends a station to those it lists.
//
// Parameters:
//   - station: the station.
func (f *stationLister) add(station *stations.Station) {
	f.listed = append(f.listed, *station)
}

// newRadioRig builds the rig on the Radio view.
//
// The directory finds the Browse board's stations and lists a few tags, countries and languages.
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *radioRig: the rig.
func newRadioRig(t *testing.T) *radioRig {
	t.Helper()

	dir := radiotest.NewDirectory(radiotest.BrowseStations())
	dir.TagList = []directory.Count{{Name: "eclectic", Code: "", Stations: 1523}, {Name: "jazz", Code: "", Stations: 900}}
	dir.CountryList = []directory.Count{
		{Name: "The United Kingdom Of Great Britain And Northern Ireland", Code: "GB", Stations: 4000},
		{Name: "Nowhere", Code: "", Stations: 3},
	}
	dir.LanguageList = []directory.Count{{Name: "english", Code: "en", Stations: 20000}}

	r := &radioRig{
		Rig: nil, editor: radiotest.NewStations(), dir: dir, noter: radiotest.NewNoter(), lister: nil,
	}

	r.Rig, r.lister = radioRigModel(t, assembly.RadioOptions{
		Stations: r.editor, Listing: nil, Directory: r.dir, Picks: r.noter,
	})

	return r
}

// radioRigModel builds the whole TUI on the Radio view with the editor, directory and noter in radioOpts.
//
// The TUI lists the local files of the albums board. Its Radio view lists the Radio board's
// stations in their order through a lister that takes the place of any lister radioOpts holds.
// Each station's ID is its place in the list, counted from 1. It sizes the TUI to 120x36. It is
// called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - radioOpts: what the Radio view's dialogs and Browse work with.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *stationLister: the lister of the Radio view's stations.
func radioRigModel(t *testing.T, radioOpts assembly.RadioOptions) (*rig.Rig, *stationLister) {
	t.Helper()

	listed := radiotest.BoardStations()
	for i := range listed {
		listed[i].ID = int64(i + 1)
	}

	lister := &stationLister{listed: listed}
	radioOpts.Listing = lister

	files := rig.ListingBrowser("", 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	built := rig.New(t, &rig.Config{
		Settings: nil,
		Options:  func(opts *assembly.Options) { opts.Radio = radioOpts },
		Sources:  rig.Over(files),
	})

	built.Size(120, 36)
	built.Press(panelview.TabRadio.Key())
	require.Contains(t, strings.Join(built.Lines(), "\n"), "╭─ Radio 9 stations", "the stations have loaded")

	return built, lister
}

// typeText types text one key press at a time and runs what each press starts.
//
// Parameters:
//   - text: the text.
func (r *radioRig) typeText(text string) {
	for _, char := range text {
		r.Press(string(char))
	}
}
