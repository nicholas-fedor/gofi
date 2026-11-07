// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"cmp"
	"errors"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Kind declares the dialogs of one kind of source as its boards draw them: the add dialog's
// title and width, the sign-in methods it offers, the first one open as the dialog opens, and
// what its edit offers.
type Kind struct {
	// Header is the lines the add dialog's form shows above its fields, or nil for none.
	Header *Header
	// newForm builds the kind's own form, which its add and edit show in place of the fields of
	// its methods, or is nil for a kind whose dialogs show its fields.
	newForm func(host *formHost) formHook
	// Decl is what the kind declares of itself to the frontends: its sign-in methods with their
	// pages, redirects and edit rules, and the rules its add and edit follow. A dialog takes it
	// from the accounts as it opens.
	Decl *accounts.Declaration
	// Name is the kind, as the accounts manager names it, such as subsonic.
	Name string
	// Label names the kind in the add source menu. A kind whose board words it apart from the
	// label it declares keeps the dialog's own copy, such as Navidrome / Subsonic. Any other kind
	// takes the label it declares, such as Jellyfin, once it is declared.
	Label string
	// Title is the title of the dialog that adds a source of the kind.
	Title string
	// Relink labels the button at the left of an edit that renames, which hands the source over
	// to the dialog that signs in to it again, when the kind declares one.
	Relink string
	// Methods are the sign-in methods the dialog offers, in the order its switch button goes
	// through them.
	Methods []Method
	// Failures are the failures the kind's dialogs word in their own copy, in the order they are
	// matched. Any other failure reads as [status.Failed] words it.
	Failures []Failure
	// Width is the width of the dialog that adds or signs in to a source, borders included, or 0
	// for an edit's. An edit always has an edit's width.
	Width int
	// Rows is how many fields the dialog's box is sized for, or 0 for the shown method's count.
	Rows int
	// TitlesSignIn reports whether the dialog that signs in to a source again is titled Sign in
	// to and the source's name even while its code shows alone, as YouTube's board does. Link
	// Plex keeps the kind's title.
	TitlesSignIn bool
}

// Method is one sign-in method of a kind's dialog.
type Method struct {
	// Code is how the method's code shows while the sign-in waits for its approval, or nil for
	// a method whose fields sign in at once.
	Code *Code
	// Paste is how the method's wait for the browser shows, or nil for a method whose sign-in
	// does not wait for it. A method with a paste has no Test.
	Paste *Paste
	// Name is the sign-in method, as the kind's methods name it.
	Name string
	// Switch labels the button at the left that switches to the next method, or is "" for the
	// Test button.
	Switch string
	// Fields are the method's fields, in focus order.
	Fields []Field
	// BesideTest reports whether the switch shows after Test rather than in its place, for a
	// method whose fields sign in at once and can be tested.
	BesideTest bool
}

// Code is how a method's code shows while its sign-in waits for approval, from its board.
type Code struct {
	// Label heads the code's box.
	Label string
	// Waiting is the status line while the code waits for approval.
	Waiting string
	// Link is the page the user enters a code that shows alone on, the method's page as the kind
	// declares it, or "" for a code that shows under the method's fields. A dialog whose code
	// shows alone takes the size of a dialog that shows a code alone. It names the page above the
	// code and copies it with Copy link at the left. Its code is asked for as the dialog opens.
	Link string
	// Choose heads the options the approval offers to choose from when it offers several, or is
	// "" for an approval that offers none and adds the source at once.
	Choose string
	// Intro starts the line that names the Link page, before the page, such as Open.
	Intro string
	// LabelRow is the row of the label, counted from the dialog's top border, before an edit's
	// Name. The code's box starts on the row after.
	LabelRow int
	// StatusRow is the row of the status line, counted the same way.
	StatusRow int
	// Padding is the blank cells either side of a code that shows as the service gives it, such
	// as a Google code, or 0 for a code spaced a cell apart, as Link Plex shows its code.
	Padding int
}

// Field is one field of a method's form.
type Field struct {
	// Name is the sign-in field the field fills, such as url.
	Name string
	// Label is what the form calls the field.
	Label string
	// What is what the status line names when the field is left empty, such as server URL.
	What string
	// Secret reports whether the field is masked and reaches the sign-in only as a secret. A
	// secret field is wiped once a call takes it or the dialog closes.
	Secret bool
	// Visible reports whether a secret field shows as it is typed, such as an app's client ID,
	// while it still reaches the sign-in only as a secret.
	Visible bool
	// Address reports whether a plain http address outside a private network gets a dim warning
	// under the field once it loses focus.
	Address bool
}

// Copy of the Link Plex dialogs, from their boards and in their voice.
const (
	// plexTitle is the dialog's title.
	plexTitle = "Link Plex"
	// chooseServerCopy heads the account's servers.
	chooseServerCopy = "Choose a server:"
	// linkAgainCopy is the button of an edit that links the server again through plex.tv.
	linkAgainCopy = "Link again"
)

// Copy of the Add Jellyfin dialog, from its boards and in their voice.
const (
	// jellyfinTitle is the dialog's title.
	jellyfinTitle = "Add Jellyfin"
	// quickConnectCodeCopy labels the code.
	quickConnectCodeCopy = "Quick Connect code"
	// jellyfinWaitingCopy is the status line while the code waits for approval.
	jellyfinWaitingCopy = "Waiting for approval in Jellyfin"
	// usePasswordCopy switches to the password method.
	usePasswordCopy = "Use password"
	// quickConnectCopy switches back to Quick Connect.
	quickConnectCopy = "Quick Connect"
)

// Layout of the Add Jellyfin dialog, from its Quick Connect board.
const (
	// jellyfinWidth is the width of the dialog that adds or signs in to a server.
	jellyfinWidth = 60
	// jellyfinRows is how many fields the password method asks for, which gives both methods
	// their height.
	jellyfinRows = 3
	// quickCodeLabelRow is the row of the code's label.
	quickCodeLabelRow = 6
	// quickStatusRow is the row of the status line.
	quickStatusRow = 11
)

// Jellyfin returns the declaration of the dialogs of a Jellyfin server: its address and the
// Quick Connect code the user approves in Jellyfin, or its address, user and password.
//
// Returns:
//   - Kind: the declaration.
func Jellyfin() Kind {
	return Kind{
		Name: accounts.KindJellyfin, Label: "",
		Title: jellyfinTitle, Relink: "", Width: jellyfinWidth, Rows: jellyfinRows,
		Header: nil, Failures: nil, TitlesSignIn: false, Decl: undeclared(accounts.KindJellyfin), newForm: nil,
		Methods: []Method{
			{
				Name: signin.MethodQuickConnect, Switch: usePasswordCopy, BesideTest: false,
				Fields: []Field{fieldURL()}, Paste: nil,
				Code: &Code{
					Label: quickConnectCodeCopy, Waiting: jellyfinWaitingCopy, LabelRow: quickCodeLabelRow,
					StatusRow: quickStatusRow, Link: "", Choose: "", Intro: "", Padding: 0,
				},
			},
			{
				Name: signin.MethodPassword, Switch: quickConnectCopy, BesideTest: false, Code: nil, Paste: nil,
				Fields: []Field{fieldURL(), fieldUser(), fieldPassword()},
			},
		},
	}
}

// Plex returns the declaration of the dialogs of a Plex server. The user enters its code at the
// page Plex declares, and the code shows alone with its countdown. Then the account's servers show to
// choose from when it owns several. Its edit renames the server, and Link again signs in to it
// again.
//
// Returns:
//   - Kind: the declaration.
func Plex() Kind {
	return Kind{
		Name: accounts.KindPlex, Label: "",
		Title: plexTitle, Relink: linkAgainCopy, Width: signindialog.CodeWidth, Rows: 0,
		Header: nil, Failures: nil, TitlesSignIn: false, Decl: undeclared(accounts.KindPlex), newForm: nil,
		Methods: []Method{{
			Name: signin.MethodCode, Switch: "", BesideTest: false, Fields: nil, Paste: nil,
			Code: &Code{
				Label: "", Waiting: signindialog.WaitingCopy, LabelRow: signindialog.CodeRow - 1,
				StatusRow: signindialog.CodeStatusRow, Link: "", Choose: chooseServerCopy,
				Intro: signindialog.OpenCopy, Padding: 0,
			},
		}},
	}
}

// Kinds returns the declaration of every kind the account dialog serves, the one list of them,
// in the order the add source menu lists them.
//
// Returns:
//   - []Kind: the declarations: Jellyfin, Navidrome / Subsonic, Plex, SoundCloud and YouTube.
func Kinds() []Kind {
	return []Kind{Jellyfin(), Subsonic(), Plex(), SoundCloud(), YouTube()}
}

// Declared returns every kind the account dialog serves, as [Kinds] lists them, each with what
// accts declares of it, such as its label. A kind accts do not declare, or every kind with no
// accts, stays as [Kinds] lists it.
//
// Parameters:
//   - accts: hands out what each kind declares, or nil.
//
// Returns:
//   - []Kind: the kinds, declared.
func Declared(accts Accounts) []Kind {
	kinds := Kinds()
	for i := range kinds {
		kinds[i] = withDeclaration(accts, kinds[i])
	}

	return kinds
}

// Named returns the declaration of the kind the accounts manager names name, from [Kinds].
//
// Parameters:
//   - name: the kind, such as [accounts.KindJellyfin].
//
// Returns:
//   - Kind: the declaration.
//   - bool: whether the account dialog declares the kind.
func Named(name string) (Kind, bool) {
	for _, kind := range Kinds() {
		if kind.Name == name {
			return kind, true
		}
	}

	return Kind{}, false
}

// Word returns the status line of a failed sign-in, in the kind's own words for the failures
// it tells apart, or as [status.Failed] words it.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func (k *Kind) Word(err error) form.Status {
	for _, known := range k.Failures {
		if errors.Is(err, known.Is) {
			return form.Status{Text: known.Text, Tone: form.ToneFailed}
		}
	}

	return status.Failed(err)
}

// declare gives the kind what it declares of itself: the declaration, its label where the dialog
// has no copy of its own, the page each of its codes shows alone on, and the redirect address its
// header names.
//
// Parameters:
//   - decl: the kind's declaration, as the accounts hand it out.
func (k *Kind) declare(decl *accounts.Declaration) {
	k.Decl = decl
	k.Label = cmp.Or(k.Label, decl.Label)
	k.Methods = slices.Clone(k.Methods)

	for i := range k.Methods {
		declared, err := signin.MethodNamed(decl.Methods, k.Methods[i].Name)
		if err != nil {
			continue
		}

		if code := k.Methods[i].Code; code != nil {
			paged := *code

			paged.Link = declared.Page
			k.Methods[i].Code = &paged
		}

		if k.Header != nil && declared.Redirect != "" {
			header := *k.Header

			header.Value = declared.Redirect
			k.Header = &header
		}
	}
}

// fields returns the fields of every method of the kind, each once, in the order they first
// appear, which is the order of the dialog's inputs.
//
// Returns:
//   - []Field: the fields.
func (k *Kind) fields() []Field {
	var all []Field

	seen := make(map[string]bool)

	for _, method := range k.Methods {
		for _, field := range method.Fields {
			if !seen[field.Name] {
				seen[field.Name] = true
				all = append(all, field)
			}
		}
	}

	return all
}

// leftNames returns the names of the buttons at the left of the method's form, in focus order.
// They are one of these:
//   - none for a method whose sign-in waits for the browser, which a test would sign in to.
//   - Test, then the switch to the next method, for a method whose switch shows beside Test.
//   - the switch to the next method.
//   - Test.
//
// Returns:
//   - []string: the buttons' names, as [Dialog.Control] takes them, or nil.
func (m *Method) leftNames() []string {
	switch {
	case m.Paste != nil:
		return nil
	case m.Switch != "" && m.BesideTest:
		return []string{TestControl, SwitchControl}
	case m.Switch != "":
		return []string{SwitchControl}
	default:
		return []string{TestControl}
	}
}

// fieldURL returns a server's address field.
//
// Returns:
//   - Field: the field.
func fieldURL() Field {
	return Field{
		Name: signin.FieldURL, Label: signindialog.ServerURLCopy, What: "server URL", Secret: false, Visible: false,
		Address: true,
	}
}

// fieldUser returns a server's user field.
//
// Returns:
//   - Field: the field.
func fieldUser() Field {
	return Field{
		Name: signin.FieldUser, Label: signindialog.UsernameCopy, What: "username", Secret: false, Visible: false,
		Address: false,
	}
}

// fieldPassword returns a server's password field.
//
// Returns:
//   - Field: the field.
func fieldPassword() Field {
	return Field{
		Name: signin.FieldPassword, Label: signindialog.PasswordCopy, What: "password", Secret: true, Visible: false,
		Address: false,
	}
}

// withDeclaration returns kind with what it declares of itself, as accts hand it out. A kind accts
// do not declare, or a dialog with no accts, keeps the kind as it is.
//
// Parameters:
//   - accts: hands out what each kind declares, or nil.
//   - kind: the kind.
//
// Returns:
//   - Kind: the kind, declared.
func withDeclaration(accts Accounts, kind Kind) Kind {
	if accts == nil {
		return kind
	}

	decl, err := accts.Declaration(kind.Name)
	if err == nil {
		kind.declare(&decl)
	}

	return kind
}

// undeclared returns the declaration of a kind before the accounts hand out its own: its name, with
// no methods and no rules.
//
// Parameters:
//   - name: the kind, such as [accounts.KindJellyfin].
//
// Returns:
//   - *accounts.Declaration: the declaration.
func undeclared(name string) *accounts.Declaration {
	return &accounts.Declaration{
		Name: name, Label: "", Home: "", DefaultName: "", Methods: nil, EditFields: nil, StoreOnSignIn: false,
		RenewsOnCheck: false, Renames: false, UserSignsIn: false, Relink: false,
	}
}
