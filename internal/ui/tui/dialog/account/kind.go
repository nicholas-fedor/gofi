// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	jellyfinkind "github.com/nicholas-fedor/gofi/internal/source/kinds/jellyfin"
	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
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
	// Name is the kind, as the accounts manager names it, such as subsonic.
	Name string
	// Label names the kind in the add source menu, such as Navidrome / Subsonic.
	Label string
	// Title is the title of the dialog that adds a source of the kind.
	Title string
	// Relink labels the button at the left of an edit that renames, which hands the source over
	// to the dialog that signs in to it again, or is "" for none.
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
	// UserSignsIn reports whether the source's credentials belong to its user. If so, an edit that
	// changes the user without signing in again is refused. An edit that gives no secret saves
	// the address alone.
	UserSignsIn bool
	// Renames reports whether the kind's edit shows the name alone and renames the source,
	// keeping its sign-in and its player. Relink shows at the left when the kind names it.
	Renames bool
	// StoreOnSignIn reports whether the kind's add and edit reach the secrets store only for a
	// sign-in the user chooses on the form. If so, they open before the store does. A sign-in
	// that finds the store closed hands over to the flow that opens it.
	StoreOnSignIn bool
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
}

// Code is how a method's code shows while its sign-in waits for approval, from its board.
type Code struct {
	// Label heads the code's box.
	Label string
	// Waiting is the status line while the code waits for approval.
	Waiting string
	// Link is the page the user enters a code that shows alone on, or "" for a code that shows
	// under the method's fields. A dialog whose code shows alone takes the size of a dialog that
	// shows a code alone. It names the page above the code and copies it with Copy link at the
	// left. Its code is asked for as the dialog opens.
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
	// EditRequired reports whether an edit needs the field filled. An add needs every field.
	EditRequired bool
	// Kept reports whether the field, left empty in an edit, keeps the stored value and reads
	// unchanged while it is away from the focus.
	Kept bool
}

// subsonicLabelCopy names Navidrome and the other Subsonic servers in the add source menu and the
// title of the dialog that adds one, as the first run's buttons name Jellyfin and Plex servers.
const subsonicLabelCopy = "Navidrome / Subsonic"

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

// Subsonic returns the declaration of the dialogs of a Navidrome or other Subsonic server: its
// address, user and password, signed in with the password method.
//
// Returns:
//   - Kind: the declaration.
func Subsonic() Kind {
	return Kind{
		Name: accounts.KindSubsonic, Label: subsonicLabelCopy, Title: "Add " + subsonicLabelCopy, Relink: "",
		Width: 0, Rows: 0,
		UserSignsIn: false, Renames: false, Header: nil, Failures: nil, TitlesSignIn: false, StoreOnSignIn: false,
		newForm: nil,
		Methods: []Method{{
			Name: subsonickind.MethodPassword, Switch: "", Code: nil, Paste: nil,
			Fields: []Field{fieldURL(), fieldUser(), fieldPassword()},
		}},
	}
}

// Jellyfin returns the declaration of the dialogs of a Jellyfin server: its address and the
// Quick Connect code the user approves in Jellyfin, or its address, user and password. The
// server's token belongs to its user.
//
// Returns:
//   - Kind: the declaration.
func Jellyfin() Kind {
	// A new password signs in as the user, so an edit that gives one needs the user too.
	user := fieldUser()

	user.EditRequired = true

	return Kind{
		Name: accounts.KindJellyfin, Label: sourcecard.KindLabel(accounts.KindJellyfin),
		Title: jellyfinTitle, Relink: "", Width: jellyfinWidth, Rows: jellyfinRows,
		UserSignsIn: true, Renames: false, Header: nil, Failures: nil, TitlesSignIn: false, StoreOnSignIn: false,
		newForm: nil,
		Methods: []Method{
			{
				Name: jellyfinkind.MethodQuickConnect, Switch: usePasswordCopy, Fields: []Field{fieldURL()}, Paste: nil,
				Code: &Code{
					Label: quickConnectCodeCopy, Waiting: jellyfinWaitingCopy, LabelRow: quickCodeLabelRow,
					StatusRow: quickStatusRow, Link: "", Choose: "", Intro: "", Padding: 0,
				},
			},
			{
				Name: jellyfinkind.MethodPassword, Switch: quickConnectCopy, Code: nil, Paste: nil,
				Fields: []Field{fieldURL(), user, fieldPassword()},
			},
		},
	}
}

// Plex returns the declaration of the dialogs of a Plex server. The user enters its code at
// plex.tv/link, and the code shows alone with its countdown. Then the account's servers show to
// choose from when it owns several. Its edit renames the server, and Link again signs in to it
// again.
//
// Returns:
//   - Kind: the declaration.
func Plex() Kind {
	return Kind{
		Name: accounts.KindPlex, Label: sourcecard.KindLabel(accounts.KindPlex),
		Title: plexTitle, Relink: linkAgainCopy, Width: signindialog.CodeWidth, Rows: 0,
		UserSignsIn: false, Renames: true, Header: nil, Failures: nil, TitlesSignIn: false, StoreOnSignIn: false,
		newForm: nil,
		Methods: []Method{{
			Name: plexkind.MethodCode, Switch: "", Fields: nil, Paste: nil,
			Code: &Code{
				Label: "", Waiting: signindialog.WaitingCopy, LabelRow: signindialog.CodeRow - 1,
				StatusRow: signindialog.CodeStatusRow, Link: plexkind.LinkPage, Choose: chooseServerCopy,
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

// AddOpensStore reports whether the secrets store opens before the kind's add does, so the user
// types no secret into a dialog whose credentials have nowhere to go. It does for every add but
// one that reaches the store only for a sign-in the user chooses.
//
// Returns:
//   - bool: whether the store opens first.
func (k *Kind) AddOpensStore() bool {
	return !k.StoreOnSignIn
}

// EditOpensStore reports whether the secrets store opens before the kind's edit does, as an
// edit that can change the credentials it keeps needs. It does not for an edit that renames
// alone, with no button that signs in again. Nor does it for an edit that reaches the store only
// for a sign-in the user chooses. It does for every other edit.
//
// Returns:
//   - bool: whether the store opens first.
func (k *Kind) EditOpensStore() bool {
	return !k.StoreOnSignIn && (!k.Renames || k.Relink != "")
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

// fieldURL returns a server's address field, which an edit needs filled.
//
// Returns:
//   - Field: the field.
func fieldURL() Field {
	return Field{
		Name: signin.FieldURL, Label: signindialog.ServerURLCopy, What: "server URL", Secret: false, Visible: false,
		Address: true, EditRequired: true, Kept: false,
	}
}

// fieldUser returns a server's user field, which an edit may leave empty.
//
// Returns:
//   - Field: the field.
func fieldUser() Field {
	return Field{
		Name: signin.FieldUser, Label: signindialog.UsernameCopy, What: "username", Secret: false, Visible: false,
		Address: false, EditRequired: false, Kept: false,
	}
}

// fieldPassword returns a server's password field, which an edit keeps when it is left empty.
//
// Returns:
//   - Field: the field.
func fieldPassword() Field {
	return Field{
		Name: signin.FieldPassword, Label: signindialog.PasswordCopy, What: "password", Secret: true, Visible: false,
		Address: false, EditRequired: false, Kept: true,
	}
}
