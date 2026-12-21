// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"crypto/subtle"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// The parameters a redirect brings back.
const (
	// paramCode holds the sign-in's code.
	paramCode = "code"
	// paramState holds the sign-in's state.
	paramState = "state"
	// paramError holds the error of a sign-in that failed.
	paramError = "error"
	// schemeSeparator separates an address's scheme from the rest.
	schemeSeparator = "://"
	// plainScheme is the scheme of a loopback redirect address.
	plainScheme = "http"
)

// Pasted reads the address a browser ended on after the sign-in.
//
// The user pastes it when the browser runs on another machine, such as over SSH, where its redirect
// cannot arrive at the loopback listener.
//
// It is checked as the listener checks the redirect. It must have the same scheme, host, port, and
// path as the redirect address, the sign-in's state, and a code. An address pasted without its
// scheme gets http://.
//
// Parameters:
//   - raw: the address, such as "http://127.0.0.1:8765/callback?code=abc&state=xyz".
//   - redirect: the sign-in's redirect address.
//   - state: the sign-in's state.
//
// Returns:
//   - secrets.Secret: the code.
//   - error: an error matching [signin.ErrBadRedirect] for an address that is not the redirect
//     address, one matching [signin.ErrOtherSignIn] for another sign-in's state or a missing code,
//     one matching [signin.ErrDenied] for a refused sign-in, or an error naming SoundCloud's error
//     code for any other error the redirect brought back. No error quotes the address.
func Pasted(raw string, redirect *url.URL, state string) (secrets.Secret, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, schemeSeparator) {
		raw = plainScheme + schemeSeparator + raw
	}

	got, err := url.Parse(raw)
	if err != nil || !sameEndpoint(got, redirect) {
		return secrets.Secret{}, errNotRedirect
	}

	return redirectCode(got.Query(), state)
}

// redirectCode reads what a redirect brings back: the state, which must be the sign-in's, with an
// error or the code.
//
// Parameters:
//   - values: the redirect's query or form.
//   - state: the sign-in's state.
//
// Returns:
//   - secrets.Secret: the code.
//   - error: an error matching [signin.ErrOtherSignIn] for another sign-in's state or a missing
//     code, one matching [signin.ErrDenied] for a refused sign-in, or an error with SoundCloud's
//     error code for any other error.
func redirectCode(values url.Values, state string) (secrets.Secret, error) {
	if subtle.ConstantTimeCompare([]byte(values.Get(paramState)), []byte(state)) != 1 || state == "" {
		return secrets.Secret{}, errState
	}

	switch code := values.Get(paramError); {
	case code == codeDenied:
		return secrets.Secret{}, errDenied
	case code != "":
		if len(code) > maxCode {
			code = ""
		}

		return secrets.Secret{}, &signInError{Code: code, Status: 0}
	default:
	}

	code := values.Get(paramCode)
	if code == "" {
		return secrets.Secret{}, errNoCode
	}

	return secrets.New(code), nil
}

// sameEndpoint reports whether an address has the redirect address's scheme, host, port, and path,
// whatever trailing slash either has.
//
// Parameters:
//   - got: the address.
//   - redirect: the redirect address.
//
// Returns:
//   - bool: whether they match.
func sameEndpoint(got, redirect *url.URL) bool {
	return strings.EqualFold(got.Scheme, redirect.Scheme) && strings.EqualFold(got.Host, redirect.Host) &&
		samePath(got.Path, redirect.Path)
}

// samePath reports whether two paths are the same, whatever trailing slash either has.
//
// Parameters:
//   - got: the path of the address.
//   - want: the path of the redirect address.
//
// Returns:
//   - bool: whether they match.
func samePath(got, want string) bool {
	return strings.TrimSuffix(got, "/") == strings.TrimSuffix(want, "/")
}
