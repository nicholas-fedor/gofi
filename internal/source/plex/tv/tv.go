// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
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

// pinCode is a sign-in code waiting for the user to approve it.
type pinCode struct {
	// Code is the code in the user's link, or the one the user enters at [LinkPage].
	Code string `json:"code"`
	// ID identifies the PIN for polling.
	ID int64 `json:"id"`
	// ExpiresIn is how many seconds the PIN is valid after plex.tv made it, or 0 when plex.tv does
	// not say.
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
	// Owned reports whether the server is the account's own rather than one shared with it.
	Owned flexBool `json:"owned"`
	// HTTPSRequired reports a server whose Secure connections setting is Required, which refuses
	// plain http on every network.
	HTTPSRequired flexBool `json:"httpsRequired"`
}

// Connection is one address of a server.
type Connection struct {
	// URI is the address, such as https://10-0-0-5.abc.plex.direct:32400. The token may be sent to
	// it only when its scheme allows that, whatever Protocol says.
	URI string `json:"uri"`
	// Protocol is http or https.
	Protocol string `json:"protocol"`
	// Local reports an address on the server's network.
	Local flexBool `json:"local"`
	// Relay reports Plex's bandwidth-limited relay, which plex.tv lists over https.
	Relay flexBool `json:"relay"`
}

// flexBool decodes a flag Plex sends as true, 1, or "1".
type flexBool bool

// codeKind is the kind of code a sign-in asks plex.tv for.
type codeKind string

// pinResult is a PIN poll response.
type pinResult struct {
	// AuthToken is the account token once the user approves, or empty before.
	AuthToken *string `json:"authToken"`
}

// user is the plex.tv user a token belongs to.
type user struct {
	// UUID identifies the user.
	UUID string `json:"uuid"`
}

// The kinds of code a sign-in asks plex.tv for.
const (
	// shortCode is the four-character code the user enters at [LinkPage].
	shortCode codeKind = "false"
	// longCode is the code the user approves through a link.
	longCode codeKind = "true"
)

// The plex.tv base address and the user's sign-in page.
const (
	// DefaultTV is plex.tv.
	DefaultTV = "https://plex.tv"
	// authPage is where the user approves a PIN.
	authPage = "https://app.plex.tv/auth#?"
)

// errPending is returned by a claim while the user has not approved the PIN yet.
var errPending = errors.New("waiting for the sign-in to be approved on plex.tv")

// ErrSignedOut is returned when plex.tv stops accepting gofi's sign-in, such as after the user
// removed gofi from the account's authorized devices. It matches [source.ErrSignIn].
var ErrSignedOut = fmt.Errorf("%w: signed out of plex.tv", source.ErrSignIn)

// The refusals of a server choice.
var (
	// ErrNoServer is returned when the account has no server, or none with the name asked for.
	ErrNoServer = errors.New("the Plex account has no server")
)

// errSeveralServers is returned when the account has several servers and no name picks one, and
// matches [signin.ErrSeveralChoices].
var errSeveralServers = signin.Failure("the Plex account has several servers", signin.ErrSeveralChoices)

// NewTV returns a plex.tv client for this gofi.
//
// Parameters:
//   - client: the HTTP client. The client keeps a copy from [httpx.Guard], because requests include
//     the account token or a PIN's code.
//   - base: plex.tv's address, such as [DefaultTV].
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

// Servers lists the Plex Media Servers the account has access to.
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

// authURL returns the page where the user approves a PIN.
//
// Parameters:
//   - pin: the PIN.
//
// Returns:
//   - string: the link to open in a browser.
func (t *TV) authURL(pin pinCode) string {
	query := url.Values{
		"clientID":                 {t.id.ClientID},
		"code":                     {pin.Code},
		"context[device][product]": {build.Name},
	}

	return authPage + query.Encode()
}

// claim checks whether the user approved a PIN.
//
// Parameters:
//   - ctx: bounds the call.
//   - pin: the PIN.
//
// Returns:
//   - secrets.Secret: the account token.
//   - error: an error while the user has not approved the PIN yet, or the call failure.
func (t *TV) claim(ctx context.Context, pin pinCode) (secrets.Secret, error) {
	target := t.base.JoinPath("api", "v2", "pins", url.PathEscape(strconv.FormatInt(pin.ID, 10)))

	target.RawQuery = url.Values{"code": {pin.Code}}.Encode()

	var result pinResult

	err := pms.GetJSON(ctx, t.http, t.id, http.MethodGet, target, secrets.Secret{}, &result)
	if err != nil {
		return secrets.Secret{}, err
	}

	if result.AuthToken == nil || *result.AuthToken == "" {
		return secrets.Secret{}, errPending
	}

	return secrets.New(*result.AuthToken), nil
}

// createPIN starts a sign-in with a kind of code. The user approves the long one through a link, or
// enters the short one at [LinkPage].
//
// Parameters:
//   - ctx: bounds the call.
//   - kind: the kind of code.
//
// Returns:
//   - pinCode: the PIN to show the user, with how long it is valid.
//   - error: the call failure.
func (t *TV) createPIN(ctx context.Context, kind codeKind) (pinCode, error) {
	target := t.base.JoinPath("api", "v2", "pins")

	target.RawQuery = url.Values{"strong": {string(kind)}}.Encode()

	var pin pinCode

	err := pms.GetJSON(ctx, t.http, t.id, http.MethodPost, target, secrets.Secret{}, &pin)
	if err != nil {
		return pinCode{}, err
	}

	if pin.ID == 0 || pin.Code == "" {
		return pinCode{}, fmt.Errorf("create PIN: %w", pms.ErrBadResponse)
	}

	return pin, nil
}

// userID returns the ID of the plex.tv user a token belongs to, which no two users share.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the account token.
//
// Returns:
//   - string: the ID, or "" when plex.tv does not say.
//   - error: [pms.ErrExpired] when the account token was revoked, or the call failure.
func (t *TV) userID(ctx context.Context, token secrets.Secret) (string, error) {
	var found user

	err := pms.GetJSON(ctx, t.http, t.id, http.MethodGet, t.base.JoinPath("api", "v2", "user"), token, &found)
	if err != nil {
		return "", err
	}

	return found.UUID, nil
}

// UnmarshalJSON accepts true, false, 1, 0, "1", and "0".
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

// choose picks the server to add from the account's servers, owned or shared. It picks the one
// named name, matched in any case. When name is empty, it picks the only one.
//
// Parameters:
//   - servers: the account's servers.
//   - name: the server's name, or "" for the only one.
//
// Returns:
//   - Resource: the server.
//   - error: [ErrNoServer] for an account with none. [ErrNoServer] with name and the servers' names
//     when none has the name. An error matching [signin.ErrSeveralChoices], with the servers'
//     names, when name is empty and the account has several.
func choose(servers []Resource, name string) (Resource, error) {
	names := make([]string, 0, len(servers))
	for i := range servers {
		names = append(names, servers[i].Name)
	}

	index := slices.IndexFunc(servers, func(server Resource) bool {
		return strings.EqualFold(server.Name, name)
	})

	switch {
	case len(servers) == 0:
		return Resource{}, ErrNoServer
	case name == "" && len(servers) == 1:
		return servers[0], nil
	case name == "":
		return Resource{}, fmt.Errorf("%w: %s", errSeveralServers, strings.Join(names, ", "))
	case index < 0:
		return Resource{}, fmt.Errorf("%w %q: the servers are %s", ErrNoServer, name, strings.Join(names, ", "))
	default:
		return servers[index], nil
	}
}

// offerable returns the servers to offer the user after a sign-in. They are the account's own,
// since servers shared with the account are listed beside them. When none is the account's own, it
// offers every server.
//
// Parameters:
//   - servers: the account's servers.
//
// Returns:
//   - []Resource: the servers to offer, in the order given.
func offerable(servers []Resource) []Resource {
	owned := make([]Resource, 0, len(servers))

	for i := range servers {
		if servers[i].Owned {
			owned = append(owned, servers[i])
		}
	}

	if len(owned) == 0 {
		return slices.Clone(servers)
	}

	return owned
}
