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
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// dialogPhase is where the Add YouTube dialog stands.
type dialogPhase int

// Adder checks yt-dlp for Add YouTube, finds the browsers its picker offers, adds the YouTube
// sources it asks for, and signs in to a source's Google account again. Its calls run outside
// the update loop. A Google account's client and sign-in go only to the secrets store, and a
// source without one never opens it. It hands back the source the TUI lists, of type S, which
// the dialog passes on untouched.
type Adder[S any] interface {
	// ProbeYouTube finds yt-dlp and the JavaScript runtimes it needs, as gofi doctor does.
	ProbeYouTube(ctx context.Context) ytdlp.Toolchain
	// AddYouTube adds a YouTube source with no account.
	AddYouTube(ctx context.Context) (S, error)
	// AddYouTubeCookies adds a YouTube source whose yt-dlp reads a browser's YouTube session.
	AddYouTubeCookies(ctx context.Context, cookies browsers.Cookies) (S, error)
	// StartYouTube starts a Google sign-in with the user's OAuth client, once the secrets store
	// is open.
	StartYouTube(ctx context.Context, id, secret secrets.Secret) (*youtube.GoogleLink, error)
	// AddYouTubeGoogle waits for the user to approve the sign-in, then adds the source, with a
	// browser's cookies beside the Google account or none.
	AddYouTubeGoogle(ctx context.Context, link *youtube.GoogleLink, cookies *browsers.Cookies) (S, error)
	// StartYouTubeAgain starts a new Google sign-in for the source with key, with the OAuth
	// client it keeps.
	StartYouTubeAgain(ctx context.Context, key string) (*youtube.GoogleLink, error)
	// RelinkYouTube waits for the user to approve the sign-in, then keeps it for the source with
	// key.
	RelinkYouTube(ctx context.Context, key string, link *youtube.GoogleLink) (S, error)
	// FoundBrowsers lists the browsers yt-dlp reads cookies from, with their profiles on this
	// computer, the ones found first.
	FoundBrowsers(ctx context.Context) ([]browsers.Found, error)
}

// Editor edits a YouTube source the Edit dialog opened on. Its calls run outside the update
// loop.
type Editor[S any] interface {
	// EditYouTube gives the source with key a new name, turns its browser's cookies on, off or to
	// another browser, and turns the Google account it keeps on or off.
	EditYouTube(ctx context.Context, key, name string, login youtube.Login) (S, error)
	// EditYouTubeGoogle waits for the user to approve the sign-in, then gives the source with key
	// a new name, the Google account, and a browser's cookies beside it or none.
	EditYouTubeGoogle(
		ctx context.Context, key, name string, link *youtube.GoogleLink, cookies *browsers.Cookies,
	) (S, error)
	// YouTubeClient reads the OAuth client ID the source with key keeps.
	YouTubeClient(ctx context.Context, key string) (secrets.Secret, error)
}

// Deps is what the dialogs call outside themselves, for sources the TUI lists as S.
type Deps[S any] struct {
	// Parent is the context the waits for approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Adder checks yt-dlp, adds the sources and signs in to Google.
	Adder Adder[S]
	// Editor edits the source the Edit dialog opened on.
	Editor Editor[S]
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
type Dialog[S any] struct {
	// expires is when the code stops being valid, by now.
	expires time.Time
	// deps checks yt-dlp, adds the source, signs in to Google and edits the source.
	deps Deps[S]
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
	_ dialog.Dialog     = (*Dialog[struct{}])(nil)
	_ dialog.GapLister  = (*Dialog[struct{}])(nil)
	_ dialog.OverDrawer = (*Dialog[struct{}])(nil)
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
func New[S any](deps Deps[S], mode youtube.Mode) *Dialog[S] {
	browserList := browserChoices(nil, runtime.GOOS)

	add := &Dialog[S]{
		expires: time.Time{}, deps: deps, cancel: nil, link: nil, keep: nil,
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
func NewSignIn[S any](deps Deps[S], src *signin.Source) *Dialog[S] {
	signIn := New(deps, youtube.ModeGoogle)

	signIn.relink, signIn.title, signIn.phase = src.Key, signin.Title(src.Name), phaseAdding
	signIn.status, signIn.focus = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, copyControl

	return signIn
}

// Mode returns the ways to reach the account the dialog has checked.
//
// Returns:
//   - youtube.Mode: the ways, [youtube.ModeNone] for neither.
func (d *Dialog[S]) Mode() youtube.Mode {
	login := youtube.Login{Cookies: nil, Channel: "", Google: d.google}
	if d.cookies {
		login.Cookies = &browsers.Cookies{Browser: fallbackBrowser, Profile: ""}
	}

	return login.Mode()
}

// Release stops the wait for approval and wipes the client ID and secret, as the dialog closes.
func (d *Dialog[S]) Release() {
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
func (d *Dialog[S]) check(control int) {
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
func (d *Dialog[S]) checked(control int) bool {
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
func (d *Dialog[S]) controls() []int {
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
func (d *Dialog[S]) field() *form.Input {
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
func (d *Dialog[S]) showsCode() bool {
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
func (d *Dialog[S]) toggle(control int) bool {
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
