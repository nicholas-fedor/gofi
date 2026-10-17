// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"runtime"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// youtubePhase is where the Add YouTube dialog stands.
type youtubePhase int

// youtubeDialog is the Add YouTube dialog: two rows the user checks on their own, Browser
// cookies and Google account, each with its fields, which stay in place and dim while the row is
// unchecked, and the status of yt-dlp. Neither row checked is no account. A checked Google
// account then shows the code the user enters at Google's device page while the sign-in waits
// for approval. It signs in to a source's Google account again the same way, from the code on,
// and edits a source with its name first and the rows it reaches the account through checked.
// The wait stops when the dialog closes, and the client ID and secret stay in their fields only
// until it closes.
//
// A youtubeDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for land.
type youtubeDialog struct {
	// expires is when the code stops being valid, by now.
	expires time.Time
	// parent is the context the wait for approval derives from.
	parent context.Context //nolint:containedctx // The wait stops on its own when the dialog closes.
	// adder checks yt-dlp, adds the source and signs in to Google.
	adder youtubeAdder
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// now reads the clock the countdown counts with.
	now func() time.Time
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// link is the Google sign-in whose code shows, or nil.
	link *youtube.GoogleLink
	// keep is the browser cookies the Google sign-in in flight keeps beside the Google account,
	// or nil for none.
	keep *browsers.Cookies
	// keptID is the client ID the edited source keeps, as the store gave it, or empty until it
	// is read.
	keptID secrets.Secret
	// relink is the key of the source the dialog signs in to again, or "" for a new source.
	relink string
	// editing is the key of the source the dialog edits, or "" outside an edit.
	editing string
	// title is the dialog's title.
	title string
	// had is how an edited source reached the account as the dialog opened, or no account
	// outside an edit.
	had youtube.Login
	// status is the status line of a call or of input the dialog refused, or blank for probe's.
	status form.Status
	// probe is what the check of yt-dlp found, as the status line shows it.
	probe form.Status
	// browsers are the browsers the picker offers, the ones found on this computer first.
	browsers []browserChoice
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
	// profile is the chosen profile in the chosen browser's profiles, or lastUsed for the one the
	// browser used last.
	profile int
	// focus is the control in focus.
	focus int
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// phase is where the dialog stands.
	phase youtubePhase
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

// Phases of the Add YouTube dialog.
const (
	// youtubeChoosing shows the rows that reach the account and their fields.
	youtubeChoosing youtubePhase = iota + 1
	// youtubeAdding adds the source, or asks Google for a code.
	youtubeAdding
	// youtubeWaiting shows the code while the user approves it, then adds the source.
	youtubeWaiting
	// youtubeFailed shows why signing in again stopped.
	youtubeFailed
)

// Controls of the Add YouTube dialog's form, in focus order. The fields of an unchecked row take
// no focus.
const (
	// youtubeCookiesControl checks or unchecks the Browser cookies row.
	youtubeCookiesControl = iota
	// youtubeBrowserControl is the browser picker.
	youtubeBrowserControl
	// youtubeProfileControl is the profile picker.
	youtubeProfileControl
	// youtubeGoogleControl checks or unchecks the Google account row.
	youtubeGoogleControl
	// youtubeClientIDControl is the Client ID field.
	youtubeClientIDControl
	// youtubeSecretControl is the Client secret field.
	youtubeSecretControl
	// youtubeCancelControl is the Cancel button.
	youtubeCancelControl
	// youtubeAddControl is the Add source button, or an edit's Save.
	youtubeAddControl
	// youtubeNameControl is the Name field of an edit, before the rows.
	youtubeNameControl
	// youtubeMenuControl is the open picker menu's box, which takes the clicks between its
	// entries.
	youtubeMenuControl
	// youtubeMenuItems is the place of the open picker menu's first entry, which the others
	// follow.
	youtubeMenuItems
)

// Controls of the Add YouTube dialog while the code shows, and the browser it starts on.
const (
	// youtubeCopyControl is the Copy link button while the code shows.
	youtubeCopyControl = 0
	// youtubeCodeCancelControl is the Cancel button while the code shows.
	youtubeCodeCancelControl = 1
)

// newYouTubeDialog returns the Add YouTube dialog on the form, with the rows mode names checked
// and the focus on the Browser cookies row, or in the Client ID field once the Google account
// row is checked.
//
// Parameters:
//   - parent: the context the wait for approval derives from.
//   - adder: checks yt-dlp, adds the source and signs in to Google.
//   - run: turns work into a command that runs outside the update loop.
//   - now: reads the clock the countdown counts with.
//   - mode: the ways checked as the dialog opens, [youtube.ModeNone] for neither.
//
// Returns:
//   - *youtubeDialog: the dialog.
func newYouTubeDialog(
	parent context.Context, adder youtubeAdder, run runFunc, now func() time.Time, mode youtube.Mode,
) *youtubeDialog {
	choices := browserChoices(nil, runtime.GOOS)

	dialog := &youtubeDialog{
		expires: time.Time{}, parent: parent, adder: adder, run: run, now: now, cancel: nil, link: nil, keep: nil,
		relink: "", editing: "", title: youtubeTitle, status: form.Status{Text: "", Tone: form.ToneNone},
		probe:    form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy},
		browsers: choices, name: form.NewInput(""), clientID: form.NewInput(""), clientSecret: form.NewMaskedInput(),
		menu: pickerMenu{control: 0, cursor: 0, open: false}, browser: startBrowser(choices), profile: lastUsed,
		focus: youtubeCookiesControl, had: youtube.Login{Cookies: nil, Channel: "", Google: false}, gen: 0,
		phase:   youtubeChoosing,
		cookies: mode == youtube.ModeCookies || mode == youtube.ModeBoth,
		google:  mode == youtube.ModeGoogle || mode == youtube.ModeBoth, picked: false, kept: false,
		keptID: secrets.Secret{},
	}

	if dialog.google {
		dialog.focus = youtubeClientIDControl
	}

	return dialog
}

// newYouTubeSignIn returns the dialog that signs in to a source's Google account again, which
// asks Google for a code as it opens.
//
// Parameters:
//   - parent: the context the wait for approval derives from.
//   - adder: signs in to Google.
//   - run: turns work into a command that runs outside the update loop.
//   - now: reads the clock the countdown counts with.
//   - src: the source, by key and name.
//
// Returns:
//   - *youtubeDialog: the dialog, titled Sign in to and the source's name.
func newYouTubeSignIn(parent context.Context, adder youtubeAdder, run runFunc, now func() time.Time, src *Source,
) *youtubeDialog {
	dialog := newYouTubeDialog(parent, adder, run, now, youtube.ModeGoogle)

	dialog.relink, dialog.title, dialog.phase = src.Key, signInDialogTitle(src.Name), youtubeAdding
	dialog.status, dialog.focus = form.Status{Text: connectingCopy, Tone: form.ToneBusy}, youtubeCopyControl

	return dialog
}

// Release stops the wait for approval and wipes the client ID and secret, as the dialog closes.
func (d *youtubeDialog) Release() {
	d.stopWait()
	d.clientID.Wipe()
	d.clientSecret.Wipe()

	d.keptID = secrets.Secret{}
}

// check checks the row of a control, the row itself or one of its fields, and clears a refusal
// of the rows before when that changes it.
//
// Parameters:
//   - control: the control.
func (d *youtubeDialog) check(control int) {
	if !d.checked(control) {
		d.toggle(control)
	}
}

// checked reports whether the row of a control, the row itself or one of its fields, is checked.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - bool: whether its row is checked, false for a control outside the rows.
func (d *youtubeDialog) checked(control int) bool {
	switch control {
	case youtubeCookiesControl, youtubeBrowserControl, youtubeProfileControl:
		return d.cookies
	case youtubeGoogleControl, youtubeClientIDControl, youtubeSecretControl:
		return d.google
	default:
		return false
	}
}

// controls returns the controls that take focus, in order: on the form, an edit's Name, each
// row, the fields of a checked row after it, then Cancel and Add source, and while the code
// shows, Copy link and Cancel.
//
// Returns:
//   - []int: the controls.
func (d *youtubeDialog) controls() []int {
	if d.showsCode() {
		return []int{youtubeCopyControl, youtubeCodeCancelControl}
	}

	order := []int{youtubeCookiesControl}
	if d.editing != "" {
		order = slices.Insert(order, 0, youtubeNameControl)
	}

	if d.cookies {
		order = append(order, youtubeBrowserControl, youtubeProfileControl)
	}

	order = append(order, youtubeGoogleControl)
	if d.google {
		order = append(order, youtubeClientIDControl, youtubeSecretControl)
	}

	return append(order, youtubeCancelControl, youtubeAddControl)
}

// field returns the text field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a row, a picker or a button has focus.
func (d *youtubeDialog) field() *form.Input {
	if d.showsCode() {
		return nil
	}

	switch d.focus {
	case youtubeNameControl:
		return &d.name
	case youtubeClientIDControl:
		return &d.clientID
	case youtubeSecretControl:
		return &d.clientSecret
	default:
		return nil
	}
}

// showsCode reports whether the dialog shows the Google code in place of the form: while the
// sign-in waits for approval, and always while it signs in to a source again.
//
// Returns:
//   - bool: whether the code shows.
func (d *youtubeDialog) showsCode() bool {
	return d.relink != "" || d.phase == youtubeWaiting
}

// toggle checks or unchecks the row of a control, the row itself or one of its fields, and
// clears a refusal of the rows before.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - bool: whether the control belongs to a row.
func (d *youtubeDialog) toggle(control int) bool {
	switch control {
	case youtubeCookiesControl, youtubeBrowserControl, youtubeProfileControl:
		d.cookies = !d.cookies
	case youtubeGoogleControl, youtubeClientIDControl, youtubeSecretControl:
		d.google = !d.google
	default:
		return false
	}

	d.status = form.Status{Text: "", Tone: form.ToneNone}

	return true
}
