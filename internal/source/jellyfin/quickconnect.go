// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// QuickConnectCode is a Quick Connect sign-in waiting for the user to approve its code in Jellyfin.
// It belongs to the device ID of the client that started it, which the token it brings is tied
// to.
type QuickConnectCode struct {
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

// ErrQuickConnectOff is returned when the server has Quick Connect turned off. It matches
// [signin.ErrMethodOff].
var ErrQuickConnectOff = signin.Failure("quick connect is turned off on the server", signin.ErrMethodOff)

// CheckQuickConnect reports whether the user approved a Quick Connect code.
//
// Parameters:
//   - ctx: bounds the call.
//   - qc: the sign-in.
//
// Returns:
//   - bool: whether the code was approved.
//   - error: [ErrQuickConnectOff], or the call failure.
func (c *Client) CheckQuickConnect(ctx context.Context, qc *QuickConnectCode) (bool, error) {
	var state quickConnectResult

	err := c.getJSON(ctx, quickConnectStatePath, url.Values{"secret": {qc.Secret.Reveal()}}, &state)
	if errors.Is(err, ErrBadCredentials) {
		return false, fmt.Errorf("%s: %w", quickConnectStatePath, ErrQuickConnectOff)
	}

	if err != nil {
		return false, err
	}

	return state.Authenticated, nil
}

// FinishQuickConnect trades an approved Quick Connect sign-in for an access token, which the
// client then sends.
//
// Parameters:
//   - ctx: bounds the call.
//   - qc: the approved sign-in.
//
// Returns:
//   - Auth: the token and the user's ID and name.
//   - error: [ErrBadCredentials] for a sign-in not approved, or the call failure.
func (c *Client) FinishQuickConnect(ctx context.Context, qc *QuickConnectCode) (Auth, error) {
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
		return Auth{}, fmt.Errorf("quick connect: %w", ErrBadResponse)
	}

	c.token = secrets.New(result.AccessToken)

	return Auth{Token: c.token, UserID: result.User.ID, UserName: result.User.Name}, nil
}

// StartQuickConnect starts a Quick Connect sign-in, which the user approves by entering its
// code in Jellyfin. No password reaches gofi.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - QuickConnectCode: the sign-in, with the code to show.
//   - error: [ErrQuickConnectOff], or the call failure.
func (c *Client) StartQuickConnect(ctx context.Context) (QuickConnectCode, error) {
	var enabled bool

	err := c.getJSON(ctx, quickConnectEnabledPath, nil, &enabled)
	if err != nil {
		return QuickConnectCode{}, err
	}

	if !enabled {
		return QuickConnectCode{}, fmt.Errorf("%s: %w", quickConnectEnabledPath, ErrQuickConnectOff)
	}

	resp, err := c.do(ctx, http.MethodPost, quickConnectInitiatePath, nil, nil)
	if errors.Is(err, ErrBadCredentials) {
		return QuickConnectCode{}, fmt.Errorf("%s: %w", quickConnectInitiatePath, ErrQuickConnectOff)
	}

	if err != nil {
		return QuickConnectCode{}, err
	}

	defer func() { _ = resp.Body.Close() }()

	var started quickConnectResult

	err = decodeResponse(resp.Body, quickConnectInitiatePath, &started)
	if err != nil {
		return QuickConnectCode{}, err
	}

	if started.Secret == "" || started.Code == "" {
		return QuickConnectCode{}, fmt.Errorf("quick connect: %w", ErrBadResponse)
	}

	return QuickConnectCode{Secret: secrets.New(started.Secret), Code: started.Code}, nil
}
