// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"crypto/md5" //nolint:gosec // The Subsonic token is md5(password + salt) by specification.
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
)

// Auth is how requests prove who they are: a user with a salted token, or an API key.
type Auth struct {
	// Salt is the random salt the token was made with.
	Salt secrets.Secret
	// Token is md5(password + salt).
	Token secrets.Secret
	// APIKey replaces the user and token on servers that support it.
	APIKey secrets.Secret
	// User is the account name, empty for an API key.
	User string
}

// Credential field names in the secrets store.
const (
	// fieldSalt holds the token's salt.
	fieldSalt = "salt"
	// fieldToken holds the salted token.
	fieldToken = "token"
)

// saltBytes is the size of a new salt before hex encoding.
const saltBytes = 12

// ErrNoCredentials is returned for an Auth with neither a token nor an API key. It matches
// [source.ErrSignIn].
var ErrNoCredentials = signin.Failure("no credentials", source.ErrSignIn)

// TokenAuth turns a password into a salted token. The password itself is not kept.
//
// Parameters:
//   - user: the account name.
//   - password: the account password.
//
// Returns:
//   - Auth: the user, salt and token.
//   - error: the random source failure.
func TokenAuth(user string, password secrets.Secret) (Auth, error) {
	var raw [saltBytes]byte

	_, err := rand.Read(raw[:])
	if err != nil {
		return Auth{}, fmt.Errorf("make salt: %w", err)
	}

	salt := hex.EncodeToString(raw[:])
	sum := md5.Sum([]byte(password.Reveal() + salt)) //nolint:gosec // Required by the Subsonic API.

	return Auth{
		User:   user,
		Salt:   secrets.New(salt),
		Token:  secrets.New(hex.EncodeToString(sum[:])),
		APIKey: secrets.Secret{},
	}, nil
}

// APIKeyAuth authenticates with an OpenSubsonic API key.
//
// Parameters:
//   - key: the API key.
//
// Returns:
//   - Auth: the key alone.
func APIKeyAuth(key secrets.Secret) Auth {
	return Auth{User: "", Salt: secrets.Secret{}, Token: secrets.Secret{}, APIKey: key}
}

// AuthFromFields rebuilds credentials from the fields [Auth.Fields] stored.
//
// Parameters:
//   - user: the account name, unused with an API key.
//   - fields: the stored credential fields.
//
// Returns:
//   - Auth: the credentials.
//   - error: [ErrNoCredentials] when the fields hold neither an API key nor a token and salt.
func AuthFromFields(user string, fields map[string]secrets.Secret) (Auth, error) {
	if key, ok := fields[subsonickind.FieldAPIKey]; ok && !key.Empty() {
		return APIKeyAuth(key), nil
	}

	salt, token := fields[fieldSalt], fields[fieldToken]
	if user == "" || salt.Empty() || token.Empty() {
		return Auth{}, ErrNoCredentials
	}

	return Auth{User: user, Salt: salt, Token: token, APIKey: secrets.Secret{}}, nil
}

// Fields returns the credentials as fields for the secrets store.
//
// Returns:
//   - map[string]secrets.Secret: the API key, or the salt and token.
func (a *Auth) Fields() map[string]secrets.Secret {
	if !a.APIKey.Empty() {
		return map[string]secrets.Secret{subsonickind.FieldAPIKey: a.APIKey}
	}

	return map[string]secrets.Secret{fieldSalt: a.Salt, fieldToken: a.Token}
}

// apply adds the credentials to a request's query.
//
// Parameters:
//   - query: the request parameters.
//
// Returns:
//   - error: [ErrNoCredentials].
func (a *Auth) apply(query url.Values) error {
	switch {
	case !a.APIKey.Empty():
		query.Set("apiKey", a.APIKey.Reveal())
	case a.User != "" && !a.Token.Empty() && !a.Salt.Empty():
		query.Set("u", a.User)
		query.Set("t", a.Token.Reveal())
		query.Set("s", a.Salt.Reveal())
	default:
		return ErrNoCredentials
	}

	return nil
}
