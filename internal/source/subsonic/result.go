// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// The names of a Subsonic server that does not report its software.
const (
	// fallbackName is the source name of a Subsonic server that does not report its software.
	fallbackName = "Subsonic"
	// apiCopy is the label of a server that does not report its software, before its API version.
	apiCopy = "Subsonic API "
)

// result returns what a login found, to store and to show. It has the account's credential fields,
// never the password they came from, and the user an API key belongs to. It gives the account the name of the
// server's software and adds a summary, such as Navidrome 0.58.
//
// Parameters:
//   - rawURL: the server's address.
//   - auth: the credentials that logged in.
//   - login: what the server reported.
//
// Returns:
//   - signin.Result: the result.
func result(rawURL string, auth *api.Auth, login *api.Login) signin.Result {
	var extra map[string]string

	if login.KeyUser != "" {
		extra = map[string]string{extraKeyUser: login.KeyUser}
	}

	return signin.Result{
		Secrets: auth.Fields(), Extra: extra, Name: serverName(login.Software.Type, fallbackName), URL: rawURL,
		User: auth.User, Software: login.Software.Type, Summary: softwareLabel(&login.Software), Albums: login.Albums,
	}
}

// softwareLabel names a server's software and version, such as Navidrome 0.58.
//
// Parameters:
//   - software: what the server reported.
//
// Returns:
//   - string: the label, or Subsonic API and its version when the server does not report its
//     software.
func softwareLabel(software *api.Software) string {
	if software.Type == "" {
		return apiCopy + software.API
	}

	first, size := utf8.DecodeRuneInString(software.Type)
	label := string(unicode.ToUpper(first)) + software.Type[size:]

	return strings.TrimSpace(label + " " + software.Version)
}

// serverName returns the source name for a server that reports its software.
//
// It is the software's name with its first letter in capitals, such as Navidrome. It keeps only the
// letters, the digits, and the dot, dash, and underscore characters a source name allows. When
// nothing of the name is left, it returns the fallback name.
//
// Parameters:
//   - software: the software the server reports, such as "navidrome", or "".
//   - fallback: the name when the software gives none, such as Subsonic.
//
// Returns:
//   - string: the name, which [accounts.CheckName] accepts.
func serverName(software, fallback string) string {
	kept := strings.Map(func(char rune) rune {
		switch {
		case char < unicode.MaxASCII && (unicode.IsLetter(char) || unicode.IsDigit(char)):
			return char
		case char == '.', char == '-', char == '_':
			return char
		case unicode.IsSpace(char):
			return '-'
		default:
			return -1
		}
	}, strings.TrimSpace(software))

	kept = strings.TrimLeft(kept, ".-_")
	if kept == "" || accounts.CheckName(kept) != nil {
		return fallback
	}

	return strings.ToUpper(kept[:1]) + kept[1:]
}
