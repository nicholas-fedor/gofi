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
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TV talks to plex.tv for one gofi.
type TV struct {
	// http sends the requests.
	http *http.Client
	// base is plex.tv's client API, https://clients.plex.tv.
	base *url.URL
	// id introduces gofi.
	id identity
	// key signs device JWTs.
	key Key
}

// PIN is a sign-in code waiting for the user to approve it.
type PIN struct {
	// Code is what the user's link carries.
	Code string `json:"code"`
	// ID identifies the PIN for polling.
	ID int64 `json:"id"`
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
}

// Connection is one address of a server.
type Connection struct {
	// URI is the address, such as https://10-0-0-5.abc.plex.direct:32400.
	URI string `json:"uri"`
	// Protocol is http or https.
	Protocol string `json:"protocol"`
	// Local reports an address on the user's network.
	Local flexBool `json:"local"`
	// Relay reports Plex's bandwidth-limited relay.
	Relay flexBool `json:"relay"`
}

// flexBool decodes a flag Plex sends as true, 1 or "1".
type flexBool bool

// pinResult is a PIN poll response.
type pinResult struct {
	// AuthToken is the account JWT once the user approves, or empty before.
	AuthToken *string `json:"authToken"`
}

// The plex.tv base address and the user's sign-in page.
const (
	// DefaultTV is plex.tv's client API.
	DefaultTV = "https://clients.plex.tv"
	// authPage is where the user approves a PIN.
	authPage = "https://app.plex.tv/auth#?"
	// refreshScope is what a refreshed token may read about the user.
	refreshScope = "username"
)

// ErrPending is returned by [TV.Claim] while the user has not approved the PIN yet.
var ErrPending = errors.New("waiting for the sign-in to be approved on plex.tv")

// NewTV returns a plex.tv client for this gofi.
//
// Parameters:
//   - client: the HTTP client.
//   - base: plex.tv's client API, usually [DefaultTV].
//   - clientID: the stable client identifier.
//   - key: the device key.
//
// Returns:
//   - *TV: the client.
//   - error: a base address that does not parse.
func NewTV(client *http.Client, base, clientID string, key Key) (*TV, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("plex.tv address %q: %w", base, ErrBadResponse)
	}

	return &TV{http: client, base: parsed, key: key, id: identity{clientID: clientID}}, nil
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
		"clientID":                 {t.id.clientID},
		"code":                     {pin.Code},
		"context[device][product]": {product},
	}

	return authPage + query.Encode()
}

// Claim checks whether the user approved a PIN, proving with the device key that this gofi
// created it.
//
// Parameters:
//   - ctx: bounds the call.
//   - pin: the PIN.
//
// Returns:
//   - secrets.Secret: the account JWT.
//   - error: [ErrPending] before approval, or the call failure.
func (t *TV) Claim(ctx context.Context, pin PIN) (secrets.Secret, error) {
	target := t.base.JoinPath("api", "v2", "pins", strconv.FormatInt(pin.ID, 10))

	target.RawQuery = url.Values{"deviceJWT": {t.key.sign(t.id.clientID, nil, time.Now())}}.Encode()

	var result pinResult

	err := getJSON(ctx, t.http, t.id, http.MethodGet, target, secrets.Secret{}, nil, &result)
	if err != nil {
		return secrets.Secret{}, err
	}

	if result.AuthToken == nil || *result.AuthToken == "" {
		return secrets.Secret{}, ErrPending
	}

	return secrets.New(*result.AuthToken), nil
}

// CreatePIN starts a sign-in, registering the device key with it.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - PIN: the PIN to show the user.
//   - error: the call failure.
func (t *TV) CreatePIN(ctx context.Context) (PIN, error) {
	body := map[string]any{"jwk": t.key.publicJWK(), "strong": true}

	var pin PIN

	target := t.base.JoinPath("api", "v2", "pins")

	err := getJSON(ctx, t.http, t.id, http.MethodPost, target, secrets.Secret{}, body, &pin)
	if err != nil {
		return PIN{}, err
	}

	if pin.ID == 0 || pin.Code == "" {
		return PIN{}, fmt.Errorf("create PIN: %w", ErrBadResponse)
	}

	return pin, nil
}

// Refresh gets a new account JWT by signing a fresh nonce with the device key. It works even
// after the old token expired.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - secrets.Secret: the new account JWT.
//   - error: the call failure.
func (t *TV) Refresh(ctx context.Context) (secrets.Secret, error) {
	var nonce struct {
		// Nonce is the one-time value to sign.
		Nonce string `json:"nonce"`
	}

	err := getJSON(ctx, t.http, t.id, http.MethodGet, t.base.JoinPath("api", "v2", "auth", "nonce"),
		secrets.Secret{}, nil, &nonce)
	if err != nil {
		return secrets.Secret{}, err
	}

	signed := t.key.sign(t.id.clientID, map[string]string{"nonce": nonce.Nonce, "scope": refreshScope}, time.Now())

	var result struct {
		// AuthToken is the new account JWT.
		AuthToken string `json:"auth_token"` //nolint:tagliatelle // The plex.tv wire format uses snake_case here.
	}

	err = getJSON(ctx, t.http, t.id, http.MethodPost, t.base.JoinPath("api", "v2", "auth", "token"),
		secrets.Secret{}, map[string]string{"jwt": signed}, &result)
	if err != nil {
		return secrets.Secret{}, err
	}

	if result.AuthToken == "" {
		return secrets.Secret{}, fmt.Errorf("refresh token: %w", ErrBadResponse)
	}

	return secrets.New(result.AuthToken), nil
}

// Servers lists the Plex Media Servers the account can reach.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the account JWT.
//
// Returns:
//   - []Resource: the servers, each with its own access token.
//   - error: [ErrExpired], or the call failure.
func (t *TV) Servers(ctx context.Context, token secrets.Secret) ([]Resource, error) {
	target := t.base.JoinPath("api", "v2", "resources")

	target.RawQuery = url.Values{"includeHttps": {"1"}, "includeRelay": {"1"}}.Encode()

	var all []Resource

	err := getJSON(ctx, t.http, t.id, http.MethodGet, target, token, nil, &all)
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
		return fmt.Errorf("decode flag %s: %w", raw, ErrBadResponse)
	}

	return nil
}
