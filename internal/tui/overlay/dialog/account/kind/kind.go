// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"cmp"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Kind declares the dialogs of one kind of source as its boards draw them: the add dialog's
// title and width, the sign-in methods it offers, the first one open as the dialog opens, and
// what its edit offers.
type Kind struct {
	// Header is the lines the add dialog's form shows above its fields, or nil for none.
	Header *Header
	// Intro is the line the add dialog's form shows above its fields in place of a header, or nil
	// for none.
	Intro *Intro
	// NewForm builds the kind's own form, which its add and edit show in place of the fields of
	// its methods, or is nil for a kind whose dialogs show its fields.
	NewForm func(host *youtube.Host) *youtube.Form
	// Decl is what the kind declares of itself to the frontends: its sign-in methods with their
	// pages, redirects and edit rules, and the rules its add and edit follow. A dialog takes it
	// from the accounts as it opens. It is nil for a kind that is no source, which only adds.
	Decl *accounts.Declaration
	// Name is the kind, as the accounts manager names it, such as subsonic.
	Name string
	// Label names the kind in the add source menu. A kind whose board words it apart from the
	// label it declares keeps the dialog's own copy, such as Navidrome / Subsonic. Any other kind
	// takes the label it declares, such as Jellyfin, once it is declared.
	Label string
	// Title is the title of the dialog that adds a source of the kind.
	Title string
	// Action labels the button that adds, or is "" for Add source.
	Action string
	// Busy is the status line while the action's call runs, or "" for Connecting….
	Busy string
	// LinkedAs comes before the account a call linked, which the dialog then shows with Done in
	// place of closing, or is "" for a dialog that closes once its call succeeds.
	LinkedAs string
	// Relink labels the button at the left of an edit that renames, which hands the source over
	// to the dialog that signs in to it again, when the kind declares one.
	Relink string
	// Methods are the sign-in methods the dialog offers, in the order its switch button goes
	// through them.
	Methods []Method
	// Failures are the failures the kind's dialogs word in their own copy, in the order they are
	// matched. Any other failure reads as [status.Failed] words it.
	Failures Failures
	// Width is the width of the dialog that adds or signs in to a source, borders included, or 0
	// for an edit's. An edit always has an edit's width.
	Width int
	// Rows is how many fields the dialog's box is sized for, or 0 for the shown method's count.
	Rows int
	// TitlesSignIn reports whether the dialog that signs in to a source again is titled Sign in
	// to and the source's name even while its code shows alone, as YouTube's board does. Link
	// Plex keeps the kind's title.
	TitlesSignIn bool
	// EnterActs reports whether enter in any field after the first presses the action, as the
	// station boards do, rather than moving on until the last field.
	EnterActs bool
}

// Method is one sign-in method of a kind's dialog.
type Method struct {
	// Code is how the method's code shows while the sign-in waits for its approval, or nil for
	// a method whose fields sign in at once.
	Code *Code
	// Paste is how the method's wait for the browser shows, or nil for a method whose sign-in
	// does not wait for it. A method with a paste has no Test.
	Paste *Paste
	// Page is how the method's wait for the user to allow gofi on a page shows, or nil for a
	// method whose sign-in does not wait so. The method's secrets leave their fields as its
	// sign-in starts, and its wait stays after a failure until the dialog closes.
	Page *Page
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
	// Value is what the field holds as the dialog opens, such as an edited station's genre, or
	// "". A secret field always opens empty.
	Value string
	// Width is the field's width, or 0 for the rest of its row.
	Width int
	// Secret reports whether the field is masked and reaches the sign-in only as a secret. A
	// secret field is wiped once a call takes it or the dialog closes. A kind that is no source
	// leaves it to the rules of its target's methods, which [Rule] gives it.
	Secret bool
	// Visible reports whether a secret field shows as it is typed, such as an app's client ID,
	// while it still reaches the sign-in only as a secret.
	Visible bool
	// Address reports whether a plain http address outside a private network gets a dim warning
	// under the field once it loses focus.
	Address bool
	// Beside reports whether the field shares the row of the field before it, two cells to its
	// right, as a station's Country shares its Genre's.
	Beside bool
}

// Look is how an account dialog of a kind shows as one of its steps draws it: its title and the
// method it shows, with the fields before the method's, the buttons, the status line and the
// control in focus.
type Look struct {
	// Method is the method the dialog shows.
	Method *Method
	// Name is an edit's Name field, or nil outside an edit.
	Name *form.Input
	// Input returns the field with a sign-in name, or nil for a field the kind has not.
	Input func(name string) *form.Input
	// Status is the status line as it shows.
	Status form.Status
	// Title is the dialog's title.
	Title string
	// Fields are the method's fields as the form shows them, or none while another step shows
	// in their place.
	Fields []Field
	// Left are the buttons at the left.
	Left []form.Button
	// Right are the buttons at the right.
	Right []form.Button
	// Offset is how many fields come before the method's, which is 1 for an edit's Name and 0
	// otherwise.
	Offset int
	// Rows is how many fields the dialog's box is sized for, after an edit's Name.
	Rows int
	// Width is the width of the dialog that adds or signs in to a source, as the kind declares
	// it, or 0 for an edit's.
	Width int
	// Focus is the control in focus, by its place in the focus order.
	Focus int
}

// Declarer hands out what each kind of source declares of itself, as the accounts manager does.
type Declarer interface {
	// Declaration returns what a kind of source declares of itself: its sign-in methods with
	// their pages and edit rules, and the rules its add and edit follow.
	Declaration(kind string) (accounts.Declaration, error)
}

// Kinds returns the declaration of every kind the account dialog serves, the one list of them,
// in the order the add source menu lists them.
//
// Returns:
//   - []Kind: the declarations: Jellyfin, Navidrome / Subsonic, Plex, SoundCloud and YouTube.
func Kinds() []Kind {
	return []Kind{Jellyfin(), Subsonic(), Plex(), SoundCloud(), YouTube()}
}

// Declare returns kind with what it declares of itself, as by hands it out.
//
// A kind by does not declare, or no by, leaves kind as it is.
//
// Parameters:
//   - by: hands out what each kind declares, or nil.
//   - kind: the kind.
//
// Returns:
//   - Kind: the kind, declared.
func Declare(by Declarer, kind Kind) Kind {
	if by == nil {
		return kind
	}

	decl, err := by.Declaration(kind.Name)
	if err == nil {
		kind.adopt(&decl)
	}

	return kind
}

// Declared returns every kind the account dialog serves, as [Kinds] lists them, each with what by
// declares of it, such as its label. A kind by does not declare, or every kind with no by, stays
// as [Kinds] lists it.
//
// Parameters:
//   - by: hands out what each kind declares, or nil.
//
// Returns:
//   - []Kind: the kinds, declared.
func Declared(by Declarer) []Kind {
	kinds := Kinds()
	for i := range kinds {
		kinds[i] = Declare(by, kinds[i])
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

// Rule returns kind with each field secret as the rules of its methods say. The rules are those of
// the methods a target that is no source signs in with or adds through. A field the rules do not
// name stays as kind declares it.
//
// Parameters:
//   - kind: the kind.
//   - methods: the rules of the methods, by the names the kind's methods take.
//
// Returns:
//   - Kind: the kind, ruled.
func Rule(kind Kind, methods []signin.Method) Kind {
	kind.Methods = slices.Clone(kind.Methods)

	for i := range kind.Methods {
		method := &kind.Methods[i]

		ruled, err := signin.MethodNamed(methods, method.Name)
		if err != nil {
			continue
		}

		method.Fields = slices.Clone(method.Fields)

		for j := range method.Fields {
			for _, rule := range ruled.Fields {
				if rule.Name == method.Fields[j].Name {
					method.Fields[j].Secret = rule.Secret
				}
			}
		}
	}

	return kind
}

// Fields returns the fields of every method of the kind, each once, in the order they first
// appear, which is the order of the dialog's inputs.
//
// Returns:
//   - []Field: the fields.
func (k *Kind) Fields() []Field {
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

// adopt gives the kind what it declares of itself: the declaration, its label where the dialog
// has no copy of its own, the page each of its codes shows alone on, and the redirect address its
// header names.
//
// Parameters:
//   - decl: the kind's declaration, as the accounts hand it out.
func (k *Kind) adopt(decl *accounts.Declaration) {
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

// fieldURL returns a server's address field.
//
// Returns:
//   - Field: the field.
func fieldURL() Field {
	return Field{
		Name: signin.FieldURL, Label: signindialog.ServerURLCopy, What: "server URL", Secret: false, Visible: false,
		Address: true,
		Value:   "", Width: 0, Beside: false,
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
		Value:   "", Width: 0, Beside: false,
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
		Value:   "", Width: 0, Beside: false,
	}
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
