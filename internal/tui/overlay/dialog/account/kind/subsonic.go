// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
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
		Name: accounts.KindSubsonic, Label: subsonicLabelCopy, Title: "Add " + subsonicLabelCopy, Action: "",
		Busy: "", LinkedAs: "", Relink: "", Width: 0, Rows: subsonicRows, Intro: nil, Header: nil, Failures: nil,
		TitlesSignIn: false, EnterActs: false,
		Decl: undeclared(accounts.KindSubsonic), NewForm: nil,
		Methods: []Method{
			{
				Name: signin.MethodPassword, Switch: useAPIKeyCopy, BesideTest: true, Code: nil,
				Paste: nil, Page: nil,
				Fields: []Field{fieldURL(), fieldUser(), fieldPassword()},
			},
			{
				Name: signin.MethodAPIKey, Switch: usePasswordCopy, BesideTest: true, Code: nil,
				Paste: nil, Page: nil,
				Fields: []Field{fieldURL(), fieldAPIKey()},
			},
		},
	}
}

// fieldAPIKey returns a Subsonic server's API key field.
//
// Returns:
//   - Field: the field.
func fieldAPIKey() Field {
	return Field{
		Name: signin.FieldAPIKey, Label: apiKeyCopy, What: "API key", Secret: true, Visible: false,
		Address: false,
		Value:   "", Width: 0, Beside: false,
	}
}
