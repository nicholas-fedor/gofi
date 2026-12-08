// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Method is one way a kind of source signs in. It declares what the user gives for it, which a
// form or a command collects.
type Method struct {
	// Name identifies the method, as the kind's Begin takes it, such as [MethodPassword].
	Name string
	// Label names the method as a form shows it, such as Password or Quick Connect.
	Label string
	// Page is the page the user enters the method's code at, such as https://plex.tv/link, or ""
	// for a method that shows the user no page of its own.
	Page string
	// Redirect is the address the service sends the browser back to, which the user registers
	// with their app, or "" for a method that takes no redirect.
	Redirect string
	// Fields are what the user gives for the method, in the order a form shows them.
	Fields []Field
}

// Field is one thing the user gives a sign-in method, such as the server's address.
type Field struct {
	// Name is the key the kind's Begin reads the field under. The key is in [Inputs.Text], or
	// in [Inputs.Secrets] for a secret.
	Name string
	// Label names the field as a form shows it, such as Server address.
	Label string
	// Secret reports whether the field is a secret, which is never shown and reaches no store but
	// the secrets store.
	Secret bool
	// Optional reports whether the method signs in without the field.
	Optional bool
	// EditRequired reports whether an edit of a source needs the field filled. An add needs
	// every field the method does not mark Optional.
	EditRequired bool
	// Kept reports whether the field, left empty in an edit, keeps the value the source stores,
	// such as its password.
	Kept bool
}

// The sign-in methods, by the names the kinds' Begin takes. Each kind declares the ones it offers.
const (
	// MethodPassword signs in with the address, the user and the password, and is named after the
	// password field it takes.
	MethodPassword = FieldPassword
	// MethodAPIKey signs in with the address and an API key, as OpenSubsonic servers take.
	MethodAPIKey = "api-key"
	// MethodQuickConnect signs in with the address and a code the user approves in Jellyfin.
	MethodQuickConnect = "quick-connect"
	// MethodCode signs in with a short code the user enters at the method's Page.
	MethodCode = "code"
	// MethodLink signs in with a link the user opens to approve gofi.
	MethodLink = "link"
	// MethodApp signs in with the user's own app: its client ID and client secret under
	// [FieldClientID] and [FieldClientSecret], or the app a source signed in to again keeps.
	MethodApp = "app"
	// MethodNone reaches the service as an anonymous viewer.
	MethodNone = "none"
	// MethodCookies reaches the service through the session of a browser the user names.
	MethodCookies = "cookies"
	// MethodGoogle signs in to a Google account through the device flow, with the OAuth client
	// [FieldClientID] and [FieldClientSecret] give, or the one a source signed in to again keeps.
	MethodGoogle = "google"
)

// The names of the fields the kinds share beyond the address, the user and the password. Because
// a credential field's name is also part of its item's name in the secrets store, a name never
// changes.
const (
	// FieldAPIKey is an API key, a secret. [MethodAPIKey] takes it and the secrets store keeps it.
	FieldAPIKey = "apikey"
	// FieldServer is the name of the server to add, given as text, or "" to offer the account's.
	FieldServer = "server"
	// FieldClientID is the client ID of the user's own app or OAuth client, a secret.
	FieldClientID = "client-id"
	// FieldClientSecret is the client secret of the user's own app or OAuth client, a secret.
	FieldClientSecret = "client-secret"
	// FieldRefreshToken is an account's refresh token, which every renewal replaces.
	FieldRefreshToken = "refresh-token"
)

// MethodNamed returns the declaration of one of a kind's sign-in methods.
//
// Parameters:
//   - methods: the kind's methods.
//   - name: the method's name.
//
// Returns:
//   - *Method: the method.
//   - error: [ErrUnknownMethod] for a method the kind does not declare.
func MethodNamed(methods []Method, name string) (*Method, error) {
	for i := range methods {
		if methods[i].Name == name {
			return &methods[i], nil
		}
	}

	return nil, fmt.Errorf("%w: %q", ErrUnknownMethod, name)
}

// Inputs returns what the user gives the method, by its declared fields. Each text field gets its
// value, or "" when the text values leave it out. Each secret field with a value passed in is
// kept. A value for a field the method does not declare is left out.
//
// Parameters:
//   - values: the text fields' values, by field name.
//   - given: the secret fields' values, by field name.
//
// Returns:
//   - *Inputs: the inputs.
func (m *Method) Inputs(values map[string]string, given map[string]secrets.Secret) *Inputs {
	in := &Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{}, SignInAgain: false}

	for _, field := range m.Fields {
		if !field.Secret {
			in.Text[field.Name] = values[field.Name]

			continue
		}

		if secret, ok := given[field.Name]; ok {
			in.Secrets[field.Name] = secret
		}
	}

	return in
}
