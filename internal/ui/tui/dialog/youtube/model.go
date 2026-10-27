// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"runtime"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// dialogPhase is where the Add YouTube dialog stands.
type dialogPhase int

// Accounts adds the YouTube sources the dialogs ask for, signs in to a source's Google account
// again, edits a source and reads the OAuth client it keeps, as the accounts manager does. Its
// calls run outside the update loop. A Google account's client and refresh token go only to the
// secrets store.
type Accounts interface {
	// Begin starts adding a source of kind.
	Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error)
	// BeginAgain starts signing in to the source with key again, or editing it with a sign-in.
	BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error)
	// Add finishes a sign-in Begin started, adds the source under a name no source has, and
	// registers its player.
	Add(ctx context.Context, kind string, flow signin.Flow) (source.Connection, signin.Result, error)
	// SignInAgain finishes a sign-in BeginAgain started and stores it for the source with key.
	SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error)
	// Edit gives the source with key its new name and records the edit, which adds no sign-in.
	Edit(ctx context.Context, key, name, method string, in *signin.Inputs) (source.Connection, error)
	// EditSignIn finishes a sign-in BeginAgain started, then gives the source with key its new
	// name and the new sign-in.
	EditSignIn(ctx context.Context, key, name string, flow signin.Flow) (source.Connection, error)
	// Kept reads a credential the source with key keeps, such as its OAuth client ID.
	Kept(ctx context.Context, key, field string) (secrets.Secret, error)
}

// Tools checks yt-dlp and finds the browsers yt-dlp reads cookies from, for the dialogs.
type Tools struct {
	// Probe finds yt-dlp and the JavaScript runtimes it needs, as gofi doctor does.
	Probe func(ctx context.Context) ytdlp.Toolchain
	// Browsers lists the browsers yt-dlp reads cookies from, with their profiles on this
	// computer, the ones found first.
	Browsers func(ctx context.Context) ([]browsers.Found, error)
}

// Deps is what the dialogs call outside themselves.
type Deps struct {
	// Parent is the context the waits for approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Accounts adds the sources, signs in to Google and edits them.
	Accounts Accounts
	// Tools checks yt-dlp and finds the browsers.
	Tools Tools
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Now reads the clock the countdown counts with.
	Now func() time.Time
}

// Dialog is the Add YouTube dialog: two rows the user checks on their own, Browser
// cookies and Google account, each with its fields, which stay in place and dim while the row is
// unchecked, and the status of yt-dlp. Neither row checked is no account. A checked Google
// account then shows the code the user enters at Google's device page while the sign-in waits
// for approval. It signs in to a source's Google account again the same way, from the code on,
// and edits a source with its name first and the rows it reaches the account through checked.
// The wait stops when the dialog closes, and the client ID and secret stay in their fields only
// until it closes.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for Land.
type Dialog struct {
	// expires is when the code stops being valid, by now.
	expires time.Time
	// deps checks yt-dlp, adds the source, signs in to Google and edits the source.
	deps Deps
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// flow is the Google sign-in whose code shows, or nil.
	flow signin.Flow
	// code is the code the user enters at Google's device page, or "".
	code string
	// page is Google's device page, without its scheme, or "".
	page string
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
	phase dialogPhase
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
	// phaseChoosing shows the rows that reach the account and their fields.
	phaseChoosing dialogPhase = iota + 1
	// phaseAdding adds the source, or asks Google for a code.
	phaseAdding
	// phaseWaiting shows the code while the user approves it, then adds the source.
	phaseWaiting
	// phaseFailed shows why signing in again stopped.
	phaseFailed
)

// Controls of the Add YouTube dialog's form, in focus order. The fields of an unchecked row take
// no focus.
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

// Controls of the Add YouTube dialog while the code shows, and the browser it starts on.
const (
	// copyControl is the Copy link button while the code shows.
	copyControl = 0
	// codeCancelControl is the Cancel button while the code shows.
	codeCancelControl = 1
)

// The dialog is an open dialog that names its blank rows and draws its picker menus over
// itself.
var (
	_ dialog.Dialog     = (*Dialog)(nil)
	_ dialog.GapLister  = (*Dialog)(nil)
	_ dialog.OverDrawer = (*Dialog)(nil)
)

// New returns Add YouTube on the form, with the rows mode names checked and the focus on the
// Browser cookies row, or in the Client ID field once the Google account row is checked.
//
// Parameters:
//   - deps: the adder that checks yt-dlp, adds the source and signs in to Google, the context
//     the wait for approval derives from, how its calls run, and the clock the countdown counts
//     with.
//   - mode: the ways checked as the dialog opens, [youtube.ModeNone] for neither.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps, mode youtube.Mode) *Dialog {
	browserList := browserChoices(nil, runtime.GOOS)

	add := &Dialog{
		expires: time.Time{}, deps: deps, cancel: nil, flow: nil, code: "", page: "", keep: nil,
		relink: "", editing: "", title: title, status: form.Status{Text: "", Tone: form.ToneNone},
		probe: form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}, browsers: browserList,
		name: form.NewInput(""), clientID: form.NewInput(""), clientSecret: form.NewMaskedInput(),
		menu: pickerMenu{control: 0, cursor: 0, open: false}, browser: startBrowser(browserList), profile: lastUsed,
		focus: cookiesControl, had: youtube.Login{Cookies: nil, Channel: "", Google: false}, gen: 0,
		phase: phaseChoosing, cookies: mode == youtube.ModeCookies || mode == youtube.ModeBoth,
		google: mode == youtube.ModeGoogle || mode == youtube.ModeBoth, picked: false, kept: false,
		keptID: secrets.Secret{},
	}

	if add.google {
		add.focus = clientIDControl
	}

	return add
}

// NewSignIn returns the dialog that signs in to a source's Google account again, which asks
// Google for a code as it opens.
//
// Parameters:
//   - deps: the adder that signs in to Google, the context the wait for approval derives from,
//     how its calls run, and the clock the countdown counts with.
//   - src: the source, by key and name.
//
// Returns:
//   - *Dialog: the dialog, titled Sign in to and the source's name.
func NewSignIn(deps Deps, src *signindialog.Source) *Dialog {
	signIn := New(deps, youtube.ModeGoogle)

	signIn.relink, signIn.title, signIn.phase = src.Key, signindialog.Title(src.Name), phaseAdding
	signIn.status, signIn.focus = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, copyControl

	return signIn
}

// Mode returns the ways to reach the account the dialog has checked.
//
// Returns:
//   - youtube.Mode: the ways, [youtube.ModeNone] for neither.
func (d *Dialog) Mode() youtube.Mode {
	login := youtube.Login{Cookies: nil, Channel: "", Google: d.google}
	if d.cookies {
		login.Cookies = &browsers.Cookies{Browser: fallbackBrowser, Profile: ""}
	}

	return login.Mode()
}

// Release stops the wait for approval and wipes the client ID and secret, as the dialog closes.
func (d *Dialog) Release() {
	d.stopWait()
	d.dropFlow()
	d.clientID.Wipe()
	d.clientSecret.Wipe()

	d.keptID = secrets.Secret{}
}

// check checks the row of a control, the row itself or one of its fields, and clears a refusal
// of the rows before when that changes it.
//
// Parameters:
//   - control: the control.
func (d *Dialog) check(control int) {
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
func (d *Dialog) checked(control int) bool {
	switch control {
	case cookiesControl, browserControl, profileControl:
		return d.cookies
	case googleControl, clientIDControl, secretControl:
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
func (d *Dialog) controls() []int {
	if d.showsCode() {
		return []int{copyControl, codeCancelControl}
	}

	order := []int{cookiesControl}
	if d.editing != "" {
		order = slices.Insert(order, 0, nameControl)
	}

	if d.cookies {
		order = append(order, browserControl, profileControl)
	}

	order = append(order, googleControl)
	if d.google {
		order = append(order, clientIDControl, secretControl)
	}

	return append(order, cancelControl, addControl)
}

// field returns the text field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a row, a picker or a button has focus.
func (d *Dialog) field() *form.Input {
	if d.showsCode() {
		return nil
	}

	switch d.focus {
	case nameControl:
		return &d.name
	case clientIDControl:
		return &d.clientID
	case secretControl:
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
func (d *Dialog) showsCode() bool {
	return d.relink != "" || d.phase == phaseWaiting
}

// toggle checks or unchecks the row of a control, the row itself or one of its fields, and
// clears a refusal of the rows before.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - bool: whether the control belongs to a row.
func (d *Dialog) toggle(control int) bool {
	switch control {
	case cookiesControl, browserControl, profileControl:
		d.cookies = !d.cookies
	case googleControl, clientIDControl, secretControl:
		d.google = !d.google
	default:
		return false
	}

	d.status = form.Status{Text: "", Tone: form.ToneNone}

	return true
}
