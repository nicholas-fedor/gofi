// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Login is a login a Jellyfin server accepted. It holds the token and the user it signs in as.
// It also holds the device the token is tied to and what the server says about itself.
type Login struct {
	// Auth is the token and the user.
	Auth Auth
	// Info is the server's name and version.
	Info Info
	// URL is the server address.
	URL string
	// DeviceID is the device the token is tied to.
	DeviceID string
}

// QuickConnect is a Quick Connect sign-in to a Jellyfin server, waiting for the user to approve its
// code in Jellyfin.
type QuickConnect struct {
	// client talks to the server as the device that started the sign-in.
	client *Client
	// qc is the sign-in.
	qc quickConnectCode
	// url is the server address.
	url string
	// deviceID is the device the sign-in belongs to.
	deviceID string
}

// quickConnectCode is a Quick Connect sign-in waiting for the user to approve its code in Jellyfin.
// It belongs to the device ID of the client that started it, which the token it brings is tied to.
type quickConnectCode struct {
	// Secret trades for an access token once the code is approved.
	Secret secrets.Secret
	// Code is what the user enters in Jellyfin to approve the sign-in.
	Code string
}

// quickConnectResult is the Quick Connect state the server reports.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type quickConnectResult struct {
	// Secret trades for a token once the code is approved.
	Secret string `json:"Secret"`
	// Code is what the user enters in Jellyfin.
	Code string `json:"Code"`
	// Authenticated reports whether the code was approved.
	Authenticated bool `json:"Authenticated"`
}

// Quick Connect paths.
const (
	// quickConnectEnabledPath reports whether Quick Connect is on.
	quickConnectEnabledPath = "/QuickConnect/Enabled"
	// quickConnectInitiatePath starts a sign-in.
	quickConnectInitiatePath = "/QuickConnect/Initiate"
	// quickConnectStatePath reports whether a sign-in was approved.
	quickConnectStatePath = "/QuickConnect/Connect"
	// quickConnectAuthPath trades an approved sign-in for a token.
	quickConnectAuthPath = "/Users/AuthenticateWithQuickConnect"
)

// errQuickConnectOff is returned when the server has Quick Connect turned off, and matches
// [signin.ErrMethodOff].
var errQuickConnectOff = signin.Failure("quick connect is turned off on the server", signin.ErrMethodOff)

// LogIn trades a user name and password for an access token, and describes the server, within the
// API timeout. The password is sent once and not kept.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//   - deviceID: the device the token is tied to.
//   - user: the user name.
//   - password: the password.
//   - client: the HTTP client.
//
// Returns:
//   - Login: the login.
//   - error: a refusal of an address that is not http or https, a refusal of the credentials, or
//     the call failure.
func LogIn(
	ctx context.Context, rawURL, deviceID, user string, password secrets.Secret, client *http.Client,
) (Login, error) {
	jf, err := New(rawURL, deviceID, secrets.Secret{}, client)
	if err != nil {
		return Login{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	login, err := jf.authenticate(ctx, user, password)
	if err != nil {
		return Login{}, fmt.Errorf("log in: %w", err)
	}

	return describe(ctx, jf, &login, rawURL, deviceID)
}

// StartQuickConnect starts a Quick Connect sign-in, whose code the user enters in Jellyfin, so gofi
// never receives the password.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - rawURL: the server address.
//   - deviceID: the device the token will be tied to.
//   - client: the HTTP client.
//
// Returns:
//   - *QuickConnect: the sign-in.
//   - error: a refusal of an address that is not http or https, a failure for Quick Connect turned
//     off, or the call failure.
func StartQuickConnect(
	ctx context.Context, rawURL, deviceID string, client *http.Client,
) (*QuickConnect, error) {
	jf, err := New(rawURL, deviceID, secrets.Secret{}, client)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	qc, err := jf.initiateQuickConnect(ctx)
	if err != nil {
		return nil, fmt.Errorf("start quick connect: %w", err)
	}

	return &QuickConnect{client: jf, qc: qc, url: rawURL, deviceID: deviceID}, nil
}

// Code returns the code the user enters in Jellyfin.
//
// Returns:
//   - string: the code, such as 482193.
func (q *QuickConnect) Code() string {
	return q.qc.Code
}

// Wait checks every poll whether the user approved the code, and then trades the sign-in for an
// access token and describes the server.
//
// Parameters:
//   - ctx: bounds the wait, which stops when it ends.
//   - poll: how long to wait between checks.
//
// Returns:
//   - Login: the login.
//   - error: an error matching [signin.ErrMethodOff] when Quick Connect is turned off on the server,
//     the cancellation of ctx, or the call failure.
func (q *QuickConnect) Wait(ctx context.Context, poll time.Duration) (Login, error) {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	for {
		approved, err := q.check(ctx)
		if err != nil {
			return Login{}, err
		}

		if approved {
			break
		}

		select {
		case <-ctx.Done():
			return Login{}, fmt.Errorf("wait for quick connect: %w", ctx.Err())
		case <-ticker.C:
		}
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	login, err := q.client.finishQuickConnect(ctx, &q.qc)
	if err != nil {
		return Login{}, fmt.Errorf("finish quick connect: %w", err)
	}

	return describe(ctx, q.client, &login, q.url, q.deviceID)
}

// check asks once whether the user approved the code, within the API timeout.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - bool: whether the code was approved.
//   - error: the call failure.
func (q *QuickConnect) check(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	approved, err := q.client.checkQuickConnect(ctx, &q.qc)
	if err != nil {
		return false, fmt.Errorf("check quick connect: %w", err)
	}

	return approved, nil
}

// describe completes a login with what the server says about itself.
//
// Parameters:
//   - ctx: bounds the call.
//   - jf: the client, signed in.
//   - login: the token and the user.
//   - rawURL: the server address.
//   - deviceID: the device the token is tied to.
//
// Returns:
//   - Login: the login.
//   - error: the call failure.
func describe(
	ctx context.Context, jf *Client, login *Auth, rawURL, deviceID string,
) (Login, error) {
	info, err := jf.Info(ctx)
	if err != nil {
		return Login{}, fmt.Errorf("describe server: %w", err)
	}

	return Login{Auth: *login, Info: info, URL: rawURL, DeviceID: deviceID}, nil
}

// checkQuickConnect reports whether the user approved a Quick Connect code.
//
// Parameters:
//   - ctx: bounds the call.
//   - qc: the sign-in.
//
// Returns:
//   - bool: whether the code was approved.
//   - error: a failure for Quick Connect turned off, or the call failure.
func (c *Client) checkQuickConnect(ctx context.Context, qc *quickConnectCode) (bool, error) {
	var state quickConnectResult

	err := c.getJSON(ctx, quickConnectStatePath, url.Values{"secret": {qc.Secret.Reveal()}}, &state)
	if errors.Is(err, errBadCredentials) {
		return false, fmt.Errorf("%s: %w", quickConnectStatePath, errQuickConnectOff)
	}

	if err != nil {
		return false, err
	}

	return state.Authenticated, nil
}

// finishQuickConnect trades an approved Quick Connect sign-in for an access token, which the client
// then sends.
//
// Parameters:
//   - ctx: bounds the call.
//   - qc: the approved sign-in.
//
// Returns:
//   - Auth: the token and the user's ID and name.
//   - error: a refusal of a sign-in not approved, or the call failure.
func (c *Client) finishQuickConnect(ctx context.Context, qc *quickConnectCode) (Auth, error) {
	resp, err := c.do(ctx, http.MethodPost, quickConnectAuthPath, nil, map[string]string{"Secret": qc.Secret.Reveal()})
	if err != nil {
		return Auth{}, err
	}

	defer func() { _ = resp.Body.Close() }()

	var result authResult

	err = decodeResponse(resp.Body, quickConnectAuthPath, &result)
	if err != nil {
		return Auth{}, err
	}

	if result.AccessToken == "" || result.User.ID == "" {
		return Auth{}, fmt.Errorf("quick connect: %w", errBadResponse)
	}

	c.token = secrets.New(result.AccessToken)

	return Auth{Token: c.token, UserID: result.User.ID, UserName: result.User.Name}, nil
}

// initiateQuickConnect starts a Quick Connect sign-in, which the user approves by entering its code
// in Jellyfin, so gofi never receives the password.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - quickConnectCode: the sign-in, with the code to show.
//   - error: a failure for Quick Connect turned off, or the call failure.
func (c *Client) initiateQuickConnect(ctx context.Context) (quickConnectCode, error) {
	var enabled bool

	err := c.getJSON(ctx, quickConnectEnabledPath, nil, &enabled)
	if err != nil {
		return quickConnectCode{}, err
	}

	if !enabled {
		return quickConnectCode{}, fmt.Errorf("%s: %w", quickConnectEnabledPath, errQuickConnectOff)
	}

	resp, err := c.do(ctx, http.MethodPost, quickConnectInitiatePath, nil, nil)
	if errors.Is(err, errBadCredentials) {
		return quickConnectCode{}, fmt.Errorf("%s: %w", quickConnectInitiatePath, errQuickConnectOff)
	}

	if err != nil {
		return quickConnectCode{}, err
	}

	defer func() { _ = resp.Body.Close() }()

	var started quickConnectResult

	err = decodeResponse(resp.Body, quickConnectInitiatePath, &started)
	if err != nil {
		return quickConnectCode{}, err
	}

	if started.Secret == "" || started.Code == "" {
		return quickConnectCode{}, fmt.Errorf("quick connect: %w", errBadResponse)
	}

	return quickConnectCode{Secret: secrets.New(started.Secret), Code: started.Code}, nil
}
