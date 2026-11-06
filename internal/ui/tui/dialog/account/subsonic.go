// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
)

// Copy of the Navidrome / Subsonic dialogs, from their boards and in their voice.
const (
	// subsonicLabelCopy names Navidrome and the other Subsonic servers in the add source menu and
	// the title of the dialog that adds one, as the first run's buttons name Jellyfin and Plex
	// servers.
	subsonicLabelCopy = "Navidrome / Subsonic"
	// useAPIKeyCopy switches to the API key method.
	useAPIKeyCopy = "Use API key"
	// apiKeyCopy labels the API key field.
	apiKeyCopy = "API key"
)

// subsonicRows is how many fields the password method asks for, which gives both of Subsonic's
// methods their height.
const subsonicRows = 3

// Subsonic returns the declaration of the dialogs of a Navidrome or other Subsonic server: its
// address, user and password, or its address and an API key. Both methods keep Test, with the
// switch to the other after it.
//
// Returns:
//   - Kind: the declaration.
func Subsonic() Kind {
	return Kind{
		Name: accounts.KindSubsonic, Label: subsonicLabelCopy, Title: "Add " + subsonicLabelCopy, Relink: "",
		Width: 0, Rows: subsonicRows,
		UserSignsIn: false, Renames: false, Header: nil, Failures: nil, TitlesSignIn: false, StoreOnSignIn: false,
		newForm: nil,
		Methods: []Method{
			{
				Name: subsonickind.MethodPassword, Switch: useAPIKeyCopy, BesideTest: true, Code: nil, Paste: nil,
				Fields: []Field{fieldURL(), fieldUser(), fieldPassword()},
			},
			{
				Name: subsonickind.MethodAPIKey, Switch: usePasswordCopy, BesideTest: true, Code: nil, Paste: nil,
				Fields: []Field{fieldURL(), fieldAPIKey()},
			},
		},
	}
}

// fieldAPIKey returns a Subsonic server's API key field, which an edit on the API key method
// keeps when it is left empty.
//
// Returns:
//   - Field: the field.
func fieldAPIKey() Field {
	return Field{
		Name: subsonickind.FieldAPIKey, Label: apiKeyCopy, What: "API key", Secret: true, Visible: false,
		Address: false, EditRequired: false, Kept: true,
	}
}
