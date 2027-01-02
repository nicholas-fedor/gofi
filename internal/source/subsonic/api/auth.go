// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"crypto/md5" //nolint:gosec // The Subsonic token is md5(password + salt) by specification.
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Auth is how requests prove who they are, with a user and a salted token or with an API key.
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

// Login is what a Subsonic server that accepted a login reports.
type Login struct {
	// KeyUser is the user the API key that logged in belongs to. It is "" when the server does not say, and
	// for a login with a password.
	KeyUser string
	// Software is what the server says about itself.
	Software Software
	// Albums is how many albums the server holds, or [catalog.TotalUnknown] when it does not say.
	Albums int
}

// tokenInfo is what a server says of an API key.
type tokenInfo struct {
	// Username is the user the key belongs to.
	Username string `json:"username"`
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

// errNoCredentials is returned for an Auth with neither a token nor an API key, and matches
// [source.ErrSignIn].
var errNoCredentials = signin.Failure("no credentials", source.ErrSignIn)

// TokenAuth turns a password into a salted token, without keeping the password.
//
// Parameters:
//   - user: the account name.
//   - password: the account password.
//
// Returns:
//   - Auth: the user, salt, and token.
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
func APIKeyAuth(key secrets.Secret) Auth { //nolint:revive // It pairs with TokenAuth, each named for its credential.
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
//   - error: an error matching [source.ErrSignIn] when the fields have no API key and the user
//     name, the salt, or the token is missing.
func AuthFromFields(user string, fields map[string]secrets.Secret) (Auth, error) {
	if key, ok := fields[signin.FieldAPIKey]; ok && !key.Empty() {
		return APIKeyAuth(key), nil
	}

	salt, token := fields[fieldSalt], fields[fieldToken]
	if user == "" || salt.Empty() || token.Empty() {
		return Auth{}, errNoCredentials
	}

	return Auth{User: user, Salt: salt, Token: token, APIKey: secrets.Secret{}}, nil
}

// Fields returns the credentials as fields for the secrets store.
//
// Returns:
//   - map[string]secrets.Secret: the API key, or the salt and token.
func (a *Auth) Fields() map[string]secrets.Secret {
	if !a.APIKey.Empty() {
		return map[string]secrets.Secret{signin.FieldAPIKey: a.APIKey}
	}

	return map[string]secrets.Secret{fieldSalt: a.Salt, fieldToken: a.Token}
}

// apply adds the credentials to a request's query.
//
// Parameters:
//   - query: the request parameters.
//
// Returns:
//   - error: an error matching [source.ErrSignIn] when the credentials have no API key and the user
//     name, the token, or the salt is missing.
func (a *Auth) apply(query url.Values) error {
	switch {
	case !a.APIKey.Empty():
		query.Set("apiKey", a.APIKey.Reveal())
	case a.User != "" && !a.Token.Empty() && !a.Salt.Empty():
		query.Set("u", a.User)
		query.Set("t", a.Token.Reveal())
		query.Set("s", a.Salt.Reveal())
	default:
		return errNoCredentials
	}

	return nil
}

// keyUser returns the user the client's API key belongs to, through the tokenInfo method of the OpenSubsonic
// apiKeyAuthentication extension.
//
// Parameters:
//   - ctx: bounds the call within the API timeout.
//
// Returns:
//   - string: the user, or "" when the server lacks the method, refuses it, or does not say.
//   - error: the failure of a call the server did not answer, such as a timeout.
func (c *Client) keyUser(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	resp, err := c.call(ctx, "tokenInfo", nil)
	if err != nil {
		_, answered := errors.AsType[*APIError](err)
		if answered || cause.Of(markLacked(err)) == cause.NotFound {
			return "", nil
		}

		return "", err
	}

	if resp.TokenInfo == nil {
		return "", nil
	}

	return resp.TokenInfo.Username, nil
}

// LogIn logs in to a Subsonic server and reads what it says about itself, how many albums it holds, and the
// user of an API key. It stores nothing, so the add flows can test a login before adding the server.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - rawURL: the server address.
//   - auth: the credentials, a salted token or an API key.
//   - client: the HTTP client.
//
// Returns:
//   - Login: what the server reports.
//   - error: a refusal of an address that is not http or https, a login failure such as a refusal
//     of the credentials, or the call failure.
func LogIn(ctx context.Context, rawURL string, auth Auth, client *http.Client) (Login, error) {
	server, err := New(rawURL, auth, client)
	if err != nil {
		return Login{}, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	about, err := server.Ping(pingCtx)
	if err != nil {
		return Login{}, fmt.Errorf("log in: %w", err)
	}

	// A server that will not count its albums still accepted the login, so the count is only left
	// unknown.
	newest := catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 0, Sort: catalog.SortAdded, Reversed: false,
	}

	_, total, err := server.AlbumList(pingCtx, &newest, 0, 1)
	if err != nil {
		total = catalog.TotalUnknown
	}

	login := Login{KeyUser: "", Software: about, Albums: total}
	if auth.APIKey.Empty() {
		return login, nil
	}

	login.KeyUser, err = server.keyUser(ctx)
	if err != nil {
		return Login{}, fmt.Errorf("read the user of the API key: %w", err)
	}

	return login, nil
}
