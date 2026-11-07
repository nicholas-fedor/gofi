// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"runtime"
	"slices"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// youTubeForm is the form of the YouTube dialogs that add and edit a source. It has two rows the
// user checks on their own, Browser cookies and Google account, and the status of yt-dlp. Each row
// has its fields, which stay in place and dim while the row is unchecked. Neither row checked is
// no account. An edit shows the source's name first and the rows it reaches the account through
// checked. The client ID and secret stay in their fields only until the dialog closes.
type youTubeForm struct {
	// deps checks yt-dlp and finds the browsers. It also reads the client ID an edited source
	// keeps.
	deps Deps
	// status is the dialog's status line, which the form shows and its refusals write.
	status *form.Status
	// keptID is the client ID the edited source keeps, as the store gave it, or empty until it
	// is read.
	keptID secrets.Secret
	// editing is the key of the source the form edits, or "" for an add.
	editing string
	// had is how an edited source reached the account as the dialog opened, or no account
	// for an add.
	had youtubelogin.Login
	// probe is what the check of yt-dlp found, as the status line shows it while the dialog's
	// own is blank.
	probe form.Status
	// browsers are the browsers the picker offers, the ones found on this computer first.
	browsers []browsers.Choice
	// name is the source's name, which only an edit asks for.
	name form.Input
	// clientID is the OAuth client ID.
	clientID form.Input
	// clientSecret is the OAuth client secret, masked.
	clientSecret form.Input
	// menu is the picker menu, while one is open.
	menu pickerMenu
	// browser is the chosen browser, in browsers.
	browser int
	// profile is the chosen profile in the chosen browser's profiles, or 0 for the one the
	// browser used last, which the picker reads as Last used.
	profile int
	// focus is the control in focus.
	focus int
	// cookies reports whether the Browser cookies row is checked.
	cookies bool
	// google reports whether the Google account row is checked.
	google bool
	// picked reports whether the user chose a browser, which the browsers found then leave as
	// it is.
	picked bool
	// kept reports whether an edited source keeps a Google sign-in in the secrets store, in use
	// or not, which a save with the Google account row checked uses again.
	kept bool
}

// Controls of the YouTube form, in focus order. The fields of an unchecked row take no focus.
const (
	// cookiesControl checks or unchecks the Browser cookies row.
	cookiesControl = iota
	// browserControl is the browser picker.
	browserControl
	// profileControl is the profile picker.
	profileControl
	// googleControl checks or unchecks the Google account row.
	googleControl
	// clientIDControl is the Client ID field.
	clientIDControl
	// secretControl is the Client secret field.
	secretControl
	// cancelControl is the Cancel button.
	cancelControl
	// addControl is the Add source button, or an edit's Save.
	addControl
	// nameControl is the Name field of an edit, before the rows.
	nameControl
	// menuControl is the open picker menu's box, which takes the clicks between its
	// entries.
	menuControl
	// menuItems is the place of the open picker menu's first entry, which the others
	// follow.
	menuItems
)

// YouTube's form is a kind's own form.
var _ formHook = (*youTubeForm)(nil)

// newYouTubeForm returns the YouTube form as an add or an edit opens it. An add has neither row
// checked and the focus on the Browser cookies row. An edit has the source's name first, with the
// focus. It has the rows the source reaches the account through checked, and its browser and
// profile on their pickers. A source that keeps a Google sign-in shows its client ID once the form
// reads it, and its client secret as unchanged.
//
// Parameters:
//   - host: what the form shares with its dialog, with the source an edit edits.
//
// Returns:
//   - *youTubeForm: the form.
func newYouTubeForm(host *formHost) *youTubeForm {
	browserList := browsers.Choices(nil, runtime.GOOS)

	add := &youTubeForm{
		deps: host.deps, status: host.status, keptID: secrets.Secret{}, editing: "",
		had: youtubelogin.Login{Cookies: nil, Channel: "", Google: false}, browsers: browserList,
		probe: form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}, name: form.NewInput(""),
		clientID: form.NewInput(""), clientSecret: form.NewMaskedInput(),
		menu:    pickerMenu{control: 0, cursor: 0, open: false},
		browser: browsers.StartChoice(browserList), profile: lastUsed,
		focus: cookiesControl, cookies: false, google: false, picked: false, kept: false,
	}

	if host.src == nil {
		return add
	}

	if host.deps.Logins != nil {
		add.had, add.kept = host.deps.Logins(host.src.Key)
	}

	mode := add.had.Mode()

	add.cookies = mode == youtubelogin.ModeCookies || mode == youtubelogin.ModeBoth
	add.google = mode == youtubelogin.ModeGoogle || mode == youtubelogin.ModeBoth
	add.editing, add.name, add.focus = host.src.Key, form.NewInput(host.src.Name), nameControl

	if add.had.Cookies != nil {
		add.keepCookies(*add.had.Cookies)
	}

	return add
}

// Release wipes the client ID and secret, as the dialog closes.
func (f *youTubeForm) Release() {
	f.clientID.Wipe()
	f.clientSecret.Wipe()

	f.keptID = secrets.Secret{}
}

// check checks the row of a control, the row itself or one of its fields, and clears a refusal
// of the rows before when that changes it.
//
// Parameters:
//   - control: the control.
func (f *youTubeForm) check(control int) {
	if !f.checked(control) {
		f.toggle(control)
	}
}

// checked reports whether the row of a control, the row itself or one of its fields, is checked.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - bool: whether its row is checked, false for a control outside the rows.
func (f *youTubeForm) checked(control int) bool {
	switch control {
	case cookiesControl, browserControl, profileControl:
		return f.cookies
	case googleControl, clientIDControl, secretControl:
		return f.google
	default:
		return false
	}
}

// clear blanks the dialog's status line, so the check of yt-dlp shows again.
func (f *youTubeForm) clear() {
	*f.status = form.Status{Text: "", Tone: form.ToneNone}
}

// controls returns the controls that take focus, in order: an edit's Name, each row, the fields
// of a checked row after it, then Cancel and Add source.
//
// Returns:
//   - []int: the controls.
func (f *youTubeForm) controls() []int {
	order := []int{cookiesControl}
	if f.editing != "" {
		order = slices.Insert(order, 0, nameControl)
	}

	if f.cookies {
		order = append(order, browserControl, profileControl)
	}

	order = append(order, googleControl)
	if f.google {
		order = append(order, clientIDControl, secretControl)
	}

	return append(order, cancelControl, addControl)
}

// field returns the text field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a row, a picker or a button has focus.
func (f *youTubeForm) field() *form.Input {
	switch f.focus {
	case nameControl:
		return &f.name
	case clientIDControl:
		return &f.clientID
	case secretControl:
		return &f.clientSecret
	default:
		return nil
	}
}

// mode returns the ways to reach the account the form has checked.
//
// Returns:
//   - youtubelogin.Mode: the ways, [youtubelogin.ModeNone] for neither.
func (f *youTubeForm) mode() youtubelogin.Mode {
	login := youtubelogin.Login{Cookies: nil, Channel: "", Google: f.google}
	if f.cookies {
		login.Cookies = &browsers.Cookies{Browser: browsers.FallbackBrowser, Profile: ""}
	}

	return login.Mode()
}

// toggle checks or unchecks the row of a control, the row itself or one of its fields, and
// clears a refusal of the rows before.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - bool: whether the control belongs to a row.
func (f *youTubeForm) toggle(control int) bool {
	switch control {
	case cookiesControl, browserControl, profileControl:
		f.cookies = !f.cookies
	case googleControl, clientIDControl, secretControl:
		f.google = !f.google
	default:
		return false
	}

	f.clear()

	return true
}
