// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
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

// QuickConnect is a Quick Connect sign-in to a Jellyfin server, waiting for the user to
// approve its code in Jellyfin.
type QuickConnect struct {
	// client talks to the server as the device that started the sign-in.
	client *Client
	// qc is the sign-in.
	qc QuickConnectCode
	// url is the server address.
	url string
	// deviceID is the device the sign-in belongs to.
	deviceID string
}

// LogIn trades a user name and password for an access token and describes the server,
// within the API timeout. The password is sent once and not kept.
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
//   - error: [ErrBadURL], [ErrBadCredentials], or the call failure.
func LogIn(
	ctx context.Context, rawURL, deviceID, user string, password secrets.Secret, client *http.Client,
) (Login, error) {
	jf, err := New(rawURL, deviceID, secrets.Secret{}, client)
	if err != nil {
		return Login{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	login, err := jf.Login(ctx, user, password)
	if err != nil {
		return Login{}, fmt.Errorf("log in: %w", err)
	}

	return describe(ctx, jf, &login, rawURL, deviceID)
}

// StartQuickConnect starts a Quick Connect sign-in, whose code the user enters in
// Jellyfin. No password reaches gofi.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - rawURL: the server address.
//   - deviceID: the device the token will be tied to.
//   - client: the HTTP client.
//
// Returns:
//   - *QuickConnect: the sign-in.
//   - error: [ErrBadURL], [ErrQuickConnectOff], or the call failure.
func StartQuickConnect(
	ctx context.Context, rawURL, deviceID string, client *http.Client,
) (*QuickConnect, error) {
	jf, err := New(rawURL, deviceID, secrets.Secret{}, client)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	qc, err := jf.StartQuickConnect(ctx)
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

// Wait checks every poll whether the user approved the code, then trades the sign-in for an
// access token and describes the server.
//
// Parameters:
//   - ctx: bounds the wait, which stops when it ends.
//   - poll: how long to wait between checks.
//
// Returns:
//   - Login: the login.
//   - error: [ErrQuickConnectOff], the cancellation of ctx, or the call failure.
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

	login, err := q.client.FinishQuickConnect(ctx, &q.qc)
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

	approved, err := q.client.CheckQuickConnect(ctx, &q.qc)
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
