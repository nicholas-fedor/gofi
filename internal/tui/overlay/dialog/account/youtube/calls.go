// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// probedMsg delivers what the check of yt-dlp found.
type probedMsg struct {
	// owner is the form that asked.
	owner any
	// tools is what was found.
	tools toolchain.Toolchain
}

// browsersMsg delivers the browsers found on this computer, for the picker.
type browsersMsg struct {
	// err is why they could not be listed, or nil.
	err error
	// owner is the form that asked, which alone takes them.
	owner any
	// found are the browsers, the ones found first.
	found []browsers.Found
}

// clientMsg delivers the client ID an edited YouTube source keeps.
type clientMsg struct {
	// err is why it could not be read, or nil.
	err error
	// owner is the form that asked, which alone takes it.
	owner any
	// id is the client ID.
	id secrets.Secret
}

// Request is the call the form has its dialog make.
type Request struct {
	// In is what the form gives the sign-in.
	In *signin.Inputs
	// Method is the sign-in method.
	Method string
	// Name is the name an edit gives the source, or "" for an add.
	Name string
	// Code reports whether the sign-in shows a code to approve before the add or the save.
	Code bool
}

// Open returns what the form starts as it opens: the check of yt-dlp and the search for the
// browsers on this computer, with the read of the client ID an edited source keeps.
//
// Returns:
//   - tea.Cmd: the check, the search, and the read, which deliver a probedMsg, a browsersMsg, and a
//     clientMsg.
func (f *Form) Open() tea.Cmd {
	tools := f.deps.Tools

	return tea.Batch(f.deps.Run(func(ctx context.Context) tea.Msg {
		return probedMsg{owner: f, tools: tools.Probe(ctx)}
	}), f.deps.Run(func(ctx context.Context) tea.Msg {
		found, err := tools.Browsers(ctx)

		return browsersMsg{err: err, owner: f, found: found}
	}), f.readClient())
}

// Land takes in what the form looked up as it opened: what the check of yt-dlp found, the
// browsers found on this computer, and the client ID an edited source keeps.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was such a lookup of the form's.
func (f *Form) Land(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case probedMsg:
		if msg.owner == f {
			f.probe = probeStatus(&msg.tools, f.word)
		}

		return msg.owner == f
	case browsersMsg:
		if msg.owner == f {
			f.landBrowsers(&msg)
		}

		return msg.owner == f
	case clientMsg:
		if msg.owner == f {
			f.landClient(&msg)
		}

		return msg.owner == f
	default:
		return false
	}
}

// Failed moves the focus to Add source, or an edit's Save, once the call the form asked for failed
// and the status line says why.
func (f *Form) Failed() {
	f.focus = addControl
}

// Submit asks for the add or the save through the checked rows.
//
// An add with neither checked adds an anonymous viewer, and one with the browser cookies alone adds
// them once yt-dlp can read the profile. A checked Google account, alone or beside the cookies,
// asks Google for a code for the client. The approval adds the source with the cookies kept beside
// it.
//
// An edit saves as save does. A field left empty, or a profile yt-dlp cannot read, puts its refusal
// in the status line.
//
// Returns:
//   - *Request: the call, or nil.
func (f *Form) Submit() *Request {
	if f.editing != "" {
		return f.save()
	}

	cookies, ok := f.chosenCookies()
	if !ok {
		return nil
	}

	if f.google {
		return f.startGoogle(cookies, "")
	}

	method := signin.MethodNone
	if cookies != nil {
		method = signin.MethodCookies
	}

	return &Request{In: youtubelogin.CookiesInputs(cookies), Method: method, Name: "", Code: false}
}

// save asks for an edit's save through the checked rows, unless the name is empty or yt-dlp cannot
// read the profile.
//
// A checked Google account the source keeps no sign-in for asks Google for a code first. A new
// client typed into its row does the same. The code's approval saves the edit with the cookies
// checked beside it.
//
// Every other edit saves at once. A checked Google account uses the sign-in the source keeps, and
// the unused unchecked one keeps it in the secrets store.
//
// Returns:
//   - *Request: the call, or nil.
func (f *Form) save() *Request {
	name := strings.TrimSpace(f.name.Text())
	if name == "" {
		*f.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	cookies, ok := f.chosenCookies()
	if !ok {
		return nil
	}

	if f.signsIn() {
		return f.startGoogle(cookies, name)
	}

	in := youtubelogin.CookiesInputs(cookies)

	in.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOff
	if f.google {
		in.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOn
	}

	return &Request{In: in, Method: signin.MethodNone, Name: name, Code: false}
}

// startGoogle asks for a Google code for the client in the fields, or puts in the status line the
// first one left empty. The sign-in keeps cookies beside the Google account once approved.
//
// Parameters:
//   - cookies: the browser cookies checked beside the Google account, or nil for none.
//   - name: the name an edit gives the source, or "" for an add.
//
// Returns:
//   - *Request: the call, or nil.
func (f *Form) startGoogle(cookies *browsers.Cookies, name string) *Request {
	id, secret, ok := f.client()
	if !ok {
		return nil
	}

	in := youtubelogin.CookiesInputs(cookies)

	in.Secrets = map[string]secrets.Secret{signin.FieldClientID: id, signin.FieldClientSecret: secret}

	return &Request{In: in, Method: signin.MethodGoogle, Name: name, Code: true}
}

// client returns the OAuth client in the fields, or puts in the status line the first one left
// empty.
//
// Returns:
//   - id: the client ID.
//   - secret: the client secret.
//   - ok: whether both fields hold something.
//
//nolint:nonamedreturns // Same-type returns need names.
func (f *Form) client() (id, secret secrets.Secret, ok bool) {
	switch {
	case f.clientID.Empty():
		*f.status = form.Status{Text: status.MissingCopy + signindialog.ClientIDWhat, Tone: form.ToneFailed}
	case f.clientSecret.Empty():
		*f.status = form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed}
	default:
		return secrets.New(f.clientID.Text()), secrets.New(f.clientSecret.Text()), true
	}

	return secrets.Secret{}, secrets.Secret{}, false
}

// signsIn reports whether saving an edit signs in to Google.
//
// It does while the Google account row is checked for a source that keeps no Google sign-in. It
// also does when a new client is typed into the row: a client secret, or a client ID other than the
// one kept.
//
// Returns:
//   - bool: whether the save asks Google for a code first.
func (f *Form) signsIn() bool {
	if !f.google {
		return false
	}

	newID := !f.clientID.Empty() && f.clientID.Text() != f.keptID.Reveal()

	return !f.kept || newID || !f.clientSecret.Empty()
}

// chosenCookies returns the browser and profile of the checked Browser cookies row, or puts in the
// status line why yt-dlp cannot read the profile.
//
// Returns:
//   - *browsers.Cookies: the browser and profile, or nil while the row is unchecked.
//   - bool: whether the row is unchecked or yt-dlp can read the profile.
func (f *Form) chosenCookies() (*browsers.Cookies, bool) {
	if !f.cookies {
		return nil, true
	}

	cookies, err := browsers.NewCookies(f.browserName(), f.profileName())
	if err != nil {
		*f.status = f.word(err)

		return nil, false
	}

	return &cookies, true
}

// readClient reads the client ID an edited source keeps, for the Client ID field, outside the
// update loop.
//
// Returns:
//   - tea.Cmd: the read, which delivers a clientMsg, or nil outside an edit of a source that keeps
//     a Google sign-in.
func (f *Form) readClient() tea.Cmd {
	if f.editing == "" || !f.kept {
		return nil
	}

	accts, key := f.deps.Accounts, f.editing

	return f.deps.Run(func(ctx context.Context) tea.Msg {
		id, err := accts.Kept(ctx, key, signin.FieldClientID)

		return clientMsg{err: err, owner: f, id: id}
	})
}

// landClient fills the Client ID field with the client ID the source keeps, unless the user typed
// one first.
//
// A client ID that could not be read leaves the field as it is, and a save still uses the kept
// sign-in while no new client is typed.
//
// Parameters:
//   - msg: the client ID, or why it could not be read.
func (f *Form) landClient(msg *clientMsg) {
	if msg.err != nil {
		return
	}

	f.keptID = msg.id

	if f.clientID.Empty() {
		f.clientID = form.NewInput(msg.id.Reveal())
	}
}
