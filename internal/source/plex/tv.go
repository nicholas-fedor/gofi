// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// TV talks to plex.tv for one gofi.
type TV struct {
	// http sends the requests.
	http *http.Client
	// base is plex.tv, https://plex.tv.
	base *url.URL
	// id introduces gofi.
	id pms.Identity
}

// PIN is a sign-in code waiting for the user to approve it.
type PIN struct {
	// Code is what the user's link carries, or what the user enters at [plexkind.LinkPage].
	Code string `json:"code"`
	// ID identifies the PIN for polling.
	ID int64 `json:"id"`
	// ExpiresIn is how many seconds the PIN stays valid after plex.tv made it, or 0 when
	// plex.tv does not say.
	ExpiresIn int `json:"expiresIn"`
}

// Resource is one device on the account, such as a Plex Media Server.
type Resource struct {
	// Name is the device's name.
	Name string `json:"name"`
	// ClientIdentifier is the server's machine identifier.
	ClientIdentifier string `json:"clientIdentifier"`
	// Provides lists what the device offers, such as server.
	Provides string `json:"provides"`
	// AccessToken is the token for this server.
	AccessToken string `json:"accessToken"`
	// Connections lists the addresses the server may be reached at.
	Connections []Connection `json:"connections"`
	// Owned reports whether the account owns the server.
	Owned flexBool `json:"owned"`
	// HTTPSRequired reports a server whose Secure connections setting is Required, which
	// refuses plain http on every network.
	HTTPSRequired flexBool `json:"httpsRequired"`
}

// Connection is one address of a server.
type Connection struct {
	// URI is the address, such as https://10-0-0-5.abc.plex.direct:32400. Its scheme, not
	// Protocol, decides whether the token may travel to it.
	URI string `json:"uri"`
	// Protocol is http or https.
	Protocol string `json:"protocol"`
	// Local reports an address on the server's network, as plex.tv sees it.
	Local flexBool `json:"local"`
	// Relay reports Plex's bandwidth-limited relay, which plex.tv lists over https.
	Relay flexBool `json:"relay"`
}

// flexBool decodes a flag Plex sends as true, 1 or "1".
type flexBool bool

// pinResult is a PIN poll response.
type pinResult struct {
	// AuthToken is the account token once the user approves, or empty before.
	AuthToken *string `json:"authToken"`
}

// The plex.tv base address and the user's sign-in page.
const (
	// DefaultTV is plex.tv.
	DefaultTV = "https://plex.tv"
	// authPage is where the user approves a PIN.
	authPage = "https://app.plex.tv/auth#?"
)

// ErrPending is returned by [TV.Claim] while the user has not approved the PIN yet.
var ErrPending = errors.New("waiting for the sign-in to be approved on plex.tv")

// ErrSignedOut is returned when plex.tv stops accepting gofi's sign-in, such as after the user
// removed gofi from the account's authorized devices. It matches [source.ErrSignIn].
var ErrSignedOut = fmt.Errorf("%w: signed out of plex.tv", source.ErrSignIn)

// NewTV returns a plex.tv client for this gofi.
//
// Parameters:
//   - client: the HTTP client. The client keeps a copy from [httpx.Guard], because requests
//     carry the account token or a PIN's code.
//   - base: plex.tv's address, usually [DefaultTV].
//   - clientID: the stable client identifier, which names gofi among the account's devices.
//
// Returns:
//   - *TV: the client.
//   - error: a base address that does not parse.
func NewTV(client *http.Client, base, clientID string) (*TV, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("plex.tv address %q: %w", base, pms.ErrBadResponse)
	}

	return &TV{http: httpx.Guard(client), base: parsed, id: pms.Identity{ClientID: clientID}}, nil
}

// AuthURL returns the page where the user approves a PIN.
//
// Parameters:
//   - pin: the PIN.
//
// Returns:
//   - string: the link to open in a browser.
func (t *TV) AuthURL(pin PIN) string {
	query := url.Values{
		"clientID":                 {t.id.ClientID},
		"code":                     {pin.Code},
		"context[device][product]": {build.Name},
	}

	return authPage + query.Encode()
}

// Claim checks whether the user approved a PIN.
//
// Parameters:
//   - ctx: bounds the call.
//   - pin: the PIN.
//
// Returns:
//   - secrets.Secret: the account token.
//   - error: [ErrPending] before approval, or the call failure.
func (t *TV) Claim(ctx context.Context, pin PIN) (secrets.Secret, error) {
	target := t.base.JoinPath("api", "v2", "pins", strconv.FormatInt(pin.ID, 10))

	target.RawQuery = url.Values{"code": {pin.Code}}.Encode()

	var result pinResult

	err := pms.GetJSON(ctx, t.http, t.id, http.MethodGet, target, secrets.Secret{}, &result)
	if err != nil {
		return secrets.Secret{}, err
	}

	if result.AuthToken == nil || *result.AuthToken == "" {
		return secrets.Secret{}, ErrPending
	}

	return secrets.New(*result.AuthToken), nil
}

// CreateLinkPIN starts a sign-in with a short code the user enters at [plexkind.LinkPage].
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - PIN: the PIN to show the user, with how long it stays valid.
//   - error: the call failure.
func (t *TV) CreateLinkPIN(ctx context.Context) (PIN, error) {
	return t.requestPIN(ctx, url.Values{"strong": {"false"}})
}

// CreatePIN starts a sign-in with a long code the user approves through a link.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - PIN: the PIN to show the user.
//   - error: the call failure.
func (t *TV) CreatePIN(ctx context.Context) (PIN, error) {
	return t.requestPIN(ctx, url.Values{"strong": {"true"}})
}

// Servers lists the Plex Media Servers the account can reach.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the account token.
//
// Returns:
//   - []Resource: the servers, each with its own access token.
//   - error: [pms.ErrExpired] when the account token was revoked, or the call failure.
func (t *TV) Servers(ctx context.Context, token secrets.Secret) ([]Resource, error) {
	target := t.base.JoinPath("api", "v2", "resources")

	target.RawQuery = url.Values{"includeHttps": {"1"}, "includeRelay": {"1"}}.Encode()

	var all []Resource

	err := pms.GetJSON(ctx, t.http, t.id, http.MethodGet, target, token, &all)
	if err != nil {
		return nil, err
	}

	servers := make([]Resource, 0, len(all))

	for _, resource := range all {
		if resource.Provides == "" || strings.Contains(","+resource.Provides+",", ",server,") {
			servers = append(servers, resource)
		}
	}

	return servers, nil
}

// requestPIN starts a sign-in with the kind of code query asks plex.tv for: the long one a link
// carries, or the short one to enter at [plexkind.LinkPage].
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the request's query, which names the kind of code.
//
// Returns:
//   - PIN: the PIN.
//   - error: the call failure.
func (t *TV) requestPIN(ctx context.Context, query url.Values) (PIN, error) {
	target := t.base.JoinPath("api", "v2", "pins")

	target.RawQuery = query.Encode()

	var pin PIN

	err := pms.GetJSON(ctx, t.http, t.id, http.MethodPost, target, secrets.Secret{}, &pin)
	if err != nil {
		return PIN{}, err
	}

	if pin.ID == 0 || pin.Code == "" {
		return PIN{}, fmt.Errorf("create PIN: %w", pms.ErrBadResponse)
	}

	return pin, nil
}

// UnmarshalJSON accepts true, false, 1, 0, "1" and "0".
//
// Parameters:
//   - raw: the JSON value.
//
// Returns:
//   - error: a value that is none of those.
func (b *flexBool) UnmarshalJSON(raw []byte) error {
	var value any

	err := json.Unmarshal(raw, &value)
	if err != nil {
		return fmt.Errorf("decode flag: %w", err)
	}

	switch flag := value.(type) {
	case bool:
		*b = flexBool(flag)
	case float64:
		*b = flexBool(flag != 0)
	case string:
		*b = flexBool(flag == "1" || strings.EqualFold(flag, "true"))
	case nil:
		*b = false
	default:
		return fmt.Errorf("decode flag %s: %w", raw, pms.ErrBadResponse)
	}

	return nil
}
