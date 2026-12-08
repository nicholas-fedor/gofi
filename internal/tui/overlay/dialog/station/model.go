// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// adder adds the stations the Add station dialog asks for: the first run's setup or the Radio
// view's editor. Its calls run outside the update loop.
type adder interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
}

// editor saves the stations changed in the Edit station dialog. Its calls run outside the update
// loop.
type editor interface {
	// UpdateStation changes the name, the stream URL, the genre, the country and the logo of the
	// station with name.
	UpdateStation(ctx context.Context, name string, change stations.Change) (stations.Station, error)
}

// remover removes the stations the remove dialog confirms. Its calls run outside the update
// loop.
type remover interface {
	// RemoveStation removes the station with name.
	RemoveStation(ctx context.Context, name string) error
}

// keepers is what the station dialogs call outside themselves. A dialog uses only the one it needs.
type keepers struct {
	// Adder adds the station of the Add station dialog.
	Adder adder
	// Editor saves the station of the Edit station dialog.
	Editor editor
	// Remover removes the station of the remove dialog.
	Remover remover
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// listedStation is a listedStation the dialogs edit or remove, as the Radio view lists it.
type listedStation struct {
	// Name is the station's name.
	Name string
	// URL is its stream address.
	URL string
	// Genre is its genre, or "".
	Genre string
	// Country is its country code, or "".
	Country string
	// Logo is the link to its logo, or "".
	Logo string
}

// stationDialog is the Add station dialog or the Edit station dialog, which the account dialog runs.
//
// The Radio view's n and the first run's Radio button open Add station. The Radio view's e opens Edit
// station on the station under the cursor. Both hold the station's name, stream URL, genre, country
// and logo, drawn as the Add Navidrome / Subsonic dialog is, with the Genre and Country fields sharing
// the third row.
type stationDialog = account.Dialog

// The station's fields, by the names the dialogs' calls read them under.
const (
	// fieldName is the station's name.
	fieldName = "name"
	// fieldURL is the stream address.
	fieldURL = "url"
	// fieldGenre is the station's genre.
	fieldGenre = "genre"
	// fieldCountry is the station's country code.
	fieldCountry = "country"
	// fieldLogo is the link to the station's logo.
	fieldLogo = "logo"
)

// Copy of the station dialogs, from the Add station and Edit station boards.
const (
	// addStationCopy is the Add station dialog's title and the button that adds the station.
	addStationCopy = "Add station"
	// editStationCopy is the Edit station dialog's title.
	editStationCopy = "Edit station"
	// streamURLCopy labels the stream address.
	streamURLCopy = "Stream URL"
	// genreCopy labels the station's genre.
	genreCopy = "Genre (optional)"
	// countryCopy labels the station's country code.
	countryCopy = "Country (optional)"
	// logoCopy labels the link to the station's logo.
	logoCopy = "Logo URL (optional)"
)

// Layout and names of the station dialogs, from the Add station and Edit station boards.
const (
	// kindName names the station dialogs' kind and their one way to add or save a station.
	kindName = "station"
	// genreWidth is the width of the Genre field, which the Country field shares its row with.
	genreWidth = 38
)

// The remove dialog is an open dialog.
var _ dialog.Dialog = (*removeDialog)(nil)

// newAdd returns the Add station dialog with empty fields and the focus on the name. Enter in the
// Name field moves on to the Stream URL, and enter in a later field adds the station, as Add
// station does.
//
// Parameters:
//   - deps: the adder that adds the station, and how its call runs.
//
// Returns:
//   - *stationDialog: the dialog.
func newAdd(deps keepers) *stationDialog {
	none := listedStation{Name: "", URL: "", Genre: "", Country: "", Logo: ""}

	return account.New(dialogDeps(deps.Run, added(deps.Adder)),
		declared(addStationCopy, addStationCopy, status.AddingCopy, &none))
}

// newEdit returns the Edit station dialog of a station, its fields filled in and the focus on the
// name. Save changes the station under its old name, and Remove asks for the remove dialog.
//
// Parameters:
//   - deps: the editor that saves the station, and how its call runs.
//   - station: the station.
//
// Returns:
//   - *stationDialog: the dialog.
func newEdit(deps keepers, station *listedStation) *stationDialog {
	return account.New(dialogDeps(deps.Run, edited(deps.Editor, station)),
		declared(editStationCopy, box.SaveCopy, status.SavingCopy, station))
}

// dialogDeps returns what a station dialog calls: its target, and how its calls run.
//
// Parameters:
//   - run: turns work into a command that runs outside the update loop.
//   - target: adds or saves the station.
//
// Returns:
//   - account.Deps: what the dialog calls.
func dialogDeps(run func(fn func(ctx context.Context) tea.Msg) tea.Cmd, target *kind.Target) account.Deps {
	return account.Deps{
		Parent: nil, Accounts: nil, Logins: nil, Tools: nil, Target: target,
		Listed: nil, Run: run, Now: nil,
	}
}

// declared returns the declaration of a station dialog: the station's name and stream URL across
// the box, then its genre and its country side by side, then its logo. The dialog's action does
// without the last three.
//
// Parameters:
//   - title: the dialog's title.
//   - action: labels the button that adds or saves the station.
//   - busy: the status line while the call runs.
//   - station: the station the fields open with.
//
// Returns:
//   - kind.Kind: the declaration.
func declared(title, action, busy string, station *listedStation) kind.Kind {
	return kind.Kind{
		Name: kindName, Label: "", Title: title, Action: action, Busy: busy, LinkedAs: "", Relink: "", Width: 0,
		Rows: 0, TitlesSignIn: false, EnterActs: true, Intro: nil, Header: nil, Decl: nil, NewForm: nil,
		Failures: nil,
		Methods: []kind.Method{{
			Name: kindName, Switch: "", BesideTest: false, Code: nil, Paste: nil, Page: nil,
			Fields: []kind.Field{
				{
					Name: fieldName, Label: form.NameCopy, What: "station name", Secret: false, Visible: false,
					Address: false, Value: station.Name, Width: 0, Beside: false,
				},
				{
					Name: fieldURL, Label: streamURLCopy, What: "stream URL", Secret: false, Visible: false,
					Address: false, Value: station.URL, Width: 0, Beside: false,
				},
				{
					Name: fieldGenre, Label: genreCopy, What: "", Secret: false, Visible: false, Address: false,
					Value: station.Genre, Width: genreWidth, Beside: false,
				},
				{
					Name: fieldCountry, Label: countryCopy, What: "", Secret: false, Visible: false, Address: false,
					Value: station.Country, Width: 0, Beside: true,
				},
				{
					Name: fieldLogo, Label: logoCopy, What: "", Secret: false, Visible: false, Address: false,
					Value: station.Logo, Width: 0, Beside: false,
				},
			},
		}},
	}
}
