// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
)

// Kind declares the dialogs of one kind of source as its boards draw them: the add dialog's
// title, the sign-in method the form fills, and the form's fields in order.
type Kind struct {
	// Name is the kind, as the accounts manager names it, such as subsonic.
	Name string
	// Title is the title of the dialog that adds a source of the kind.
	Title string
	// Method is the sign-in method the form's fields fill.
	Method string
	// Fields are the form's fields, in focus order.
	Fields []Field
}

// Field is one field of a kind's form.
type Field struct {
	// Name is the sign-in field the field fills, such as url.
	Name string
	// Label is what the form calls the field.
	Label string
	// What is what the status line names when the field is left empty, such as server URL.
	What string
	// Secret reports whether the field is masked, reaches the sign-in only as a secret, and is
	// wiped once a call takes it or the dialog closes.
	Secret bool
	// Address reports whether a plain http address outside a private network gets a dim warning
	// under the field once it loses focus.
	Address bool
	// EditRequired reports whether an edit needs the field filled. An add needs every field.
	EditRequired bool
	// Kept reports whether the field, left empty in an edit, keeps the stored value and reads
	// unchanged while it is away from the focus.
	Kept bool
}

// Subsonic returns the declaration of the dialogs of a Navidrome or other Subsonic server: its
// address, user and password, signed in with the password method.
//
// Returns:
//   - Kind: the declaration.
func Subsonic() Kind {
	return Kind{
		Name: accounts.KindSubsonic, Title: "Add Navidrome / Subsonic", Method: subsonic.MethodPassword,
		Fields: []Field{
			{
				Name: signin.FieldURL, Label: signindialog.ServerURLCopy, What: "server URL", Secret: false,
				Address: true, EditRequired: true, Kept: false,
			},
			{
				Name: signin.FieldUser, Label: signindialog.UsernameCopy, What: "username", Secret: false,
				Address: false, EditRequired: false, Kept: false,
			},
			{
				Name: signin.FieldPassword, Label: signindialog.PasswordCopy, What: "password", Secret: true,
				Address: false, EditRequired: false, Kept: true,
			},
		},
	}
}
