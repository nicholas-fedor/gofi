// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"runtime"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// youtubePhase is where the Add YouTube dialog stands.
type youtubePhase int

// youtubeDialog is the Add YouTube dialog: how the source reaches the user's account, with no
// account, through a browser's cookies or through a Google account, the fields of the chosen
// way, and the status of yt-dlp. A Google account then shows the code the user enters at
// Google's device page while the sign-in waits for approval. It signs in to a source's Google
// account again the same way, from the code on, and edits a source with its name first and the
// way it reaches the account chosen. The wait stops when the dialog closes, and the client ID and
// secret stay in their fields only until it closes.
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
	// relink is the key of the source the dialog signs in to again, or "" for a new source.
	relink string
	// editing is the key of the source the dialog edits, or "" outside an edit.
	editing string
	// title is the dialog's title.
	title string
	// status is the status line of a call or of input the dialog refused, or blank for probe's.
	status flowStatus
	// probe is what the check of yt-dlp found, as the status line shows it.
	probe flowStatus
	// browsers are the browsers the picker offers, the ones found on this computer first.
	browsers []browserChoice
	// name is the source's name, which only an edit asks for.
	name textField
	// clientID is the OAuth client ID.
	clientID textField
	// clientSecret is the OAuth client secret, masked.
	clientSecret textField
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
	// mode is the chosen way to reach the account.
	mode youtube.Mode
	// was is the way an edited source reached the account as the dialog opened.
	was youtube.Mode
	// phase is where the dialog stands.
	phase youtubePhase
	// picked reports whether the user chose a browser, which the browsers found then leave as
	// it is.
	picked bool
}

// Phases of the Add YouTube dialog.
const (
	// youtubeChoosing shows the ways to reach the account and their fields.
	youtubeChoosing youtubePhase = iota + 1
	// youtubeAdding adds the source, or asks Google for a code.
	youtubeAdding
	// youtubeWaiting shows the code while the user approves it, then adds the source.
	youtubeWaiting
	// youtubeFailed shows why signing in again stopped.
	youtubeFailed
)

// Controls of the Add YouTube dialog's form, in focus order. The fields of a way the user has not
// chosen take no focus.
const (
	// youtubeNoneControl chooses no account.
	youtubeNoneControl = iota
	// youtubeCookiesControl chooses the browser cookies.
	youtubeCookiesControl
	// youtubeBrowserControl is the browser picker.
	youtubeBrowserControl
	// youtubeProfileControl is the profile picker.
	youtubeProfileControl
	// youtubeGoogleControl chooses the Google account.
	youtubeGoogleControl
	// youtubeClientIDControl is the Client ID field.
	youtubeClientIDControl
	// youtubeSecretControl is the Client secret field.
	youtubeSecretControl
	// youtubeCancelControl is the Cancel button.
	youtubeCancelControl
	// youtubeAddControl is the Add source button, or an edit's Save.
	youtubeAddControl
	// youtubeNameControl is the Name field of an edit, before the ways.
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

// newYouTubeDialog returns the Add YouTube dialog on the form, with mode chosen and the focus on
// its choice, its first field for a Google account.
//
// Parameters:
//   - parent: the context the wait for approval derives from.
//   - adder: checks yt-dlp, adds the source and signs in to Google.
//   - run: turns work into a command that runs outside the update loop.
//   - now: reads the clock the countdown counts with.
//   - mode: the way chosen as the dialog opens.
//
// Returns:
//   - *youtubeDialog: the dialog.
func newYouTubeDialog(
	parent context.Context, adder youtubeAdder, run runFunc, now func() time.Time, mode youtube.Mode,
) *youtubeDialog {
	browsers := browserChoices(nil, runtime.GOOS)

	dialog := &youtubeDialog{
		expires: time.Time{}, parent: parent, adder: adder, run: run, now: now, cancel: nil, link: nil, relink: "",
		editing: "", title: youtubeTitle, status: flowStatus{text: "", tone: toneNone},
		probe:    flowStatus{text: checkingYtdlpCopy, tone: toneBusy},
		browsers: browsers, name: newTextField(""), clientID: newTextField(""), clientSecret: newMaskedField(),
		menu: pickerMenu{control: 0, cursor: 0, open: false}, browser: startBrowser(browsers), profile: lastUsed,
		focus: youtubeNoneControl, gen: 0, mode: youtube.ModeNone, was: youtube.ModeNone, phase: youtubeChoosing,
		picked: false,
	}

	dialog.choose(mode)

	if mode == youtube.ModeGoogle {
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
	dialog.status, dialog.focus = flowStatus{text: connectingCopy, tone: toneBusy}, youtubeCopyControl

	return dialog
}

// choose picks the way to reach the account, and clears a refusal of the way before.
//
// Parameters:
//   - mode: the way.
func (d *youtubeDialog) choose(mode youtube.Mode) {
	if d.mode != mode {
		d.status = flowStatus{text: "", tone: toneNone}
	}

	d.mode = mode
}

// controls returns the controls that take focus, in order: on the form, an edit's Name, each
// way's choice, the fields of the chosen way after its choice, then Cancel and Add source, and
// while the code shows, Copy link and Cancel.
//
// Returns:
//   - []int: the controls.
func (d *youtubeDialog) controls() []int {
	if d.showsCode() {
		return []int{youtubeCopyControl, youtubeCodeCancelControl}
	}

	order := []int{youtubeNoneControl, youtubeCookiesControl}
	if d.editing != "" {
		order = slices.Insert(order, 0, youtubeNameControl)
	}

	if d.mode == youtube.ModeCookies {
		order = append(order, youtubeBrowserControl, youtubeProfileControl)
	}

	order = append(order, youtubeGoogleControl)
	if d.mode == youtube.ModeGoogle {
		order = append(order, youtubeClientIDControl, youtubeSecretControl)
	}

	return append(order, youtubeCancelControl, youtubeAddControl)
}

// field returns the text field in focus.
//
// Returns:
//   - *textField: the field, or nil while a choice, a picker or a button has focus.
func (d *youtubeDialog) field() *textField {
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

// release stops the wait for approval and wipes the client ID and secret, as the dialog closes.
func (d *youtubeDialog) release() {
	d.stopWait()
	d.clientID.wipe()
	d.clientSecret.wipe()
}

// showsCode reports whether the dialog shows the Google code in place of the form: while the
// sign-in waits for approval, and always while it signs in to a source again.
//
// Returns:
//   - bool: whether the code shows.
func (d *youtubeDialog) showsCode() bool {
	return d.relink != "" || d.phase == youtubeWaiting
}
