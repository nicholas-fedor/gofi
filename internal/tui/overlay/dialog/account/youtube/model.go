// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"runtime"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Host is what the form shares with the dialog that shows it.
type Host struct {
	// Status is the dialog's status line, which the form shows and its refusals write.
	Status *form.Status
	// Src is the source an edit edits, or nil for an add.
	Src *ask.Source
	// Word words a failure in the status line, as the dialog's kind words it.
	Word func(err error) form.Status
	// Deps is what the form calls outside itself.
	Deps Deps
}

// Deps is what the form calls outside itself.
type Deps struct {
	// Accounts reads the client ID an edited source keeps.
	Accounts Keeper
	// Logins reads how a YouTube source reaches its account, as its card says, and whether it keeps a
	// Google sign-in.
	//
	// Logins is nil to read none.
	Logins func(key string) (youtubelogin.Login, bool)
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Tools checks yt-dlp and finds the browsers.
	Tools Tools
}

// Keeper reads the credentials a source keeps, as the accounts manager does.
type Keeper interface {
	// Kept reads a credential the source with key keeps, such as its OAuth client ID.
	Kept(ctx context.Context, key, field string) (secrets.Secret, error)
}

// Tools checks yt-dlp and finds the browsers yt-dlp reads cookies from, for the form.
type Tools struct {
	// Probe finds yt-dlp and the JavaScript runtimes it needs, as gofi doctor does.
	Probe func(ctx context.Context) toolchain.Toolchain
	// Browsers lists the browsers yt-dlp reads cookies from, with their profiles on this
	// computer, the ones found first.
	Browsers func(ctx context.Context) ([]browsers.Found, error)
}

// Press is what a key or a click on the form asks of its dialog.
type Press struct {
	// Submit reports whether the press asks for the form's call.
	Submit bool
	// Closed reports whether the press closed the dialog.
	Closed bool
}

// Form is the form of the YouTube dialogs that add and edit a source. It has two rows the
// user checks on their own, Browser cookies and Google account, and the status of yt-dlp. Each row
// has its fields, which stay in place and dim while the row is unchecked. Neither row checked is
// no account. An edit shows the source's name first and the rows it reaches the account through
// checked. The client ID and secret stay in their fields only until the dialog closes.
type Form struct {
	// deps checks yt-dlp and finds the browsers. It also reads the client ID an edited source
	// keeps.
	deps Deps
	// word words a failure in the status line, as the kind words it.
	word func(err error) form.Status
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

// youTubeHeld is what the YouTube form held as it handed over to the flow that opens the secrets
// store, so the dialog opens again with it once the store opens.
//
// It holds no client secret, which never leaves the dialog that typed it.
type youTubeHeld struct {
	// clientID is the OAuth client ID typed in.
	clientID secrets.Secret
	// choice is the browser and the profile chosen, checked or not.
	choice browsers.Cookies
	// cookies reports whether the Browser cookies row was checked.
	cookies bool
	// google reports whether the form was signing in to Google, whose row the form opened again
	// checks.
	google bool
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

// New returns the YouTube form as an add or an edit opens it. An add has neither row
// checked and the focus on the Browser cookies row. An edit has the source's name first, with the
// focus. It has the rows the source reaches the account through checked, and its browser and
// profile on their pickers. A source that keeps a Google sign-in shows its client ID once the form
// reads it, and its client secret as unchanged.
//
// Parameters:
//   - host: what the form shares with its dialog, with the source an edit edits.
//
// Returns:
//   - *Form: the form.
func New(host *Host) *Form {
	browserList := browsers.Choices(nil, runtime.GOOS)

	add := &Form{
		deps: host.Deps, word: host.Word, status: host.Status, keptID: secrets.Secret{}, editing: "",
		had: youtubelogin.Login{Cookies: nil, Channel: "", Google: false}, browsers: browserList,
		probe: form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}, name: form.NewInput(""),
		clientID: form.NewInput(""), clientSecret: form.NewMaskedInput(),
		menu:    pickerMenu{control: 0, cursor: 0, open: false},
		browser: browsers.StartChoice(browserList), profile: lastUsed,
		focus: cookiesControl, cookies: false, google: false, picked: false, kept: false,
	}

	if host.Src == nil {
		return add
	}

	if host.Deps.Logins != nil {
		add.had, add.kept = host.Deps.Logins(host.Src.Key)
	}

	mode := add.had.Mode()

	add.cookies = mode == youtubelogin.ModeCookies || mode == youtubelogin.ModeBoth
	add.google = mode == youtubelogin.ModeGoogle || mode == youtubelogin.ModeBoth
	add.editing, add.name, add.focus = host.Src.Key, form.NewInput(host.Src.Name), nameControl

	if add.had.Cookies != nil {
		add.keepCookies(*add.had.Cookies)
	}

	return add
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order, as the form's zones tag it.
func (f *Form) Focus() int {
	return f.focus
}

// Held returns what the form holds, but for the client secret, and whether it was signing in to
// Google.
//
// Returns:
//   - any: the form, as a *youTubeHeld.
func (f *Form) Held() any {
	return &youTubeHeld{
		clientID: secrets.New(f.clientID.Text()),
		choice:   browsers.Cookies{Browser: f.browserName(), Profile: f.profileName()},
		cookies:  f.cookies,
		google:   f.google && (f.editing == "" || f.signsIn()),
	}
}

// Release wipes the client ID and secret, as the dialog closes.
func (f *Form) Release() {
	f.clientID.Wipe()
	f.clientSecret.Wipe()

	f.keptID = secrets.Secret{}
}

// Restore fills the form with what it held before it handed over to the secrets store.
//
// A form that was signing in to Google has its Google account row checked. An add also gets back
// the Browser cookies row checked or not, its browser and profile, and the client ID. The browsers
// found later keep that browser and profile. The add asks for the client secret again in its field,
// which takes the focus. An edit starts again from the source, with the focus in the Client ID
// field when it was signing in to Google.
//
// Parameters:
//   - held: what the form held, as Held returned it.
func (f *Form) Restore(held any) {
	kept, ok := held.(*youTubeHeld)
	if !ok {
		return
	}

	if f.editing != "" {
		if kept.google {
			f.check(googleControl)

			f.focus = clientIDControl
		}

		return
	}

	f.google, f.cookies = kept.google, kept.cookies
	f.keepCookies(kept.choice)

	f.picked = true
	f.clientID = form.NewInput(kept.clientID.Reveal())
	f.focus = secretControl
	*f.status = form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed}
}

// check checks the row of a control, the row itself or one of its fields, and clears a refusal
// of the rows before when that changes it.
//
// Parameters:
//   - control: the control.
func (f *Form) check(control int) {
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
func (f *Form) checked(control int) bool {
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
func (f *Form) clear() {
	*f.status = form.Status{Text: "", Tone: form.ToneNone}
}

// controls returns the controls that take focus, in order: an edit's Name, each row, the fields
// of a checked row after it, then Cancel and Add source.
//
// Returns:
//   - []int: the controls.
func (f *Form) controls() []int {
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
func (f *Form) field() *form.Input {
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
func (f *Form) mode() youtubelogin.Mode {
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
func (f *Form) toggle(control int) bool {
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
