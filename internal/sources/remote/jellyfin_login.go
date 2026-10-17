// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// JellyfinLogin is a login a Jellyfin server accepted: the token, the user it signs in as, the
// device the token is tied to, and what the server says about itself.
type JellyfinLogin struct {
	// Login is the token and the user.
	Login jellyfin.Login
	// sources.Server is the server's name and version.
	Server jellyfin.Server
	// URL is the server address.
	URL string
	// DeviceID is the device the token is tied to.
	DeviceID string
}

// JellyfinQuickConnect is a Quick Connect sign-in to a Jellyfin server, waiting for the user to
// approve its code in Jellyfin.
type JellyfinQuickConnect struct {
	// client talks to the server as the device that started the sign-in.
	client *jellyfin.Client
	// qc is the sign-in.
	qc jellyfin.QuickConnect
	// url is the server address.
	url string
	// deviceID is the device the sign-in belongs to.
	deviceID string
}

// deviceIDBytes is the size of a new device ID before hex encoding.
const deviceIDBytes = 16

// NewDeviceID returns a random device ID, which a Jellyfin server ties its tokens to and plex.tv
// names gofi by among an account's devices.
//
// Returns:
//   - string: the ID.
//   - error: the random source failure.
func NewDeviceID() (string, error) {
	var raw [deviceIDBytes]byte

	_, err := rand.Read(raw[:])
	if err != nil {
		return "", fmt.Errorf("make device ID: %w", err)
	}

	return "gofi-" + hex.EncodeToString(raw[:]), nil
}

// LoginJellyfin trades a user name and password for an access token and describes the server,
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
//   - JellyfinLogin: the login.
//   - error: [jellyfin.ErrBadURL], [jellyfin.ErrBadCredentials], or the call failure.
func LoginJellyfin(
	ctx context.Context, rawURL, deviceID, user string, password secrets.Secret, client *http.Client,
) (JellyfinLogin, error) {
	jf, err := jellyfin.New(rawURL, deviceID, secrets.Secret{}, client)
	if err != nil {
		return JellyfinLogin{}, err //nolint:wrapcheck // The callers name the source.
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	login, err := jf.Login(ctx, user, password)
	if err != nil {
		return JellyfinLogin{}, fmt.Errorf("log in: %w", err)
	}

	return describeJellyfin(ctx, jf, &login, rawURL, deviceID)
}

// StartJellyfinQuickConnect starts a Quick Connect sign-in, whose code the user enters in
// Jellyfin. No password reaches gofi.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - rawURL: the server address.
//   - deviceID: the device the token will be tied to.
//   - client: the HTTP client.
//
// Returns:
//   - *JellyfinQuickConnect: the sign-in.
//   - error: [jellyfin.ErrBadURL], [jellyfin.ErrQuickConnectOff], or the call failure.
func StartJellyfinQuickConnect(
	ctx context.Context, rawURL, deviceID string, client *http.Client,
) (*JellyfinQuickConnect, error) {
	jf, err := jellyfin.New(rawURL, deviceID, secrets.Secret{}, client)
	if err != nil {
		return nil, err //nolint:wrapcheck // The callers name the source.
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	qc, err := jf.StartQuickConnect(ctx)
	if err != nil {
		return nil, fmt.Errorf("start quick connect: %w", err)
	}

	return &JellyfinQuickConnect{client: jf, qc: qc, url: rawURL, deviceID: deviceID}, nil
}

// AddJellyfin adds a Jellyfin server the user signed in to as a source. Only the access token
// reaches the secrets store.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - name: the source name.
//   - login: the login.
//
// Returns:
//   - accounts.Account: the added account.
//   - error: [accounts.ErrBadName], [accounts.ErrExists], or the database or secrets failure.
func AddJellyfin(
	ctx context.Context, db *store.Store, creds secrets.Store, name string, login *JellyfinLogin,
) (accounts.Account, error) {
	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindJellyfin, Name: name, URL: login.URL, User: login.Login.UserName,
		Server: accounts.KindJellyfin, Fields: nil, ID: 0, InSearch: true,
		Extra: map[string]string{ExtraJellyfinUser: login.Login.UserID, ExtraJellyfinDevice: login.DeviceID},
	}

	added, err := accounts.Add(ctx, db, creds, &acct, jellyfinFields(login))
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return added, nil
}

// RelinkJellyfin stores a new login for a Jellyfin source the user signed in to again, keeping
// its ID and name.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source's account.
//   - login: the login.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [accounts.ErrNoAccount], or the database or secrets failure.
func RelinkJellyfin(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, login *JellyfinLogin,
) (accounts.Account, error) {
	again := *acct

	again.URL, again.User = login.URL, login.Login.UserName
	again.Extra = map[string]string{ExtraJellyfinUser: login.Login.UserID, ExtraJellyfinDevice: login.DeviceID}

	relinked, err := accounts.Relink(ctx, db, creds, &again, jellyfinFields(login))
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return relinked, nil
}

// Code returns the code the user enters in Jellyfin.
//
// Returns:
//   - string: the code, such as 482193.
func (q *JellyfinQuickConnect) Code() string {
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
//   - JellyfinLogin: the login.
//   - error: [jellyfin.ErrQuickConnectOff], the cancellation of ctx, or the call failure.
func (q *JellyfinQuickConnect) Wait(ctx context.Context, poll time.Duration) (JellyfinLogin, error) {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	for {
		approved, err := q.check(ctx)
		if err != nil {
			return JellyfinLogin{}, err
		}

		if approved {
			break
		}

		select {
		case <-ctx.Done():
			return JellyfinLogin{}, fmt.Errorf("wait for quick connect: %w", ctx.Err())
		case <-ticker.C:
		}
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	login, err := q.client.FinishQuickConnect(ctx, &q.qc)
	if err != nil {
		return JellyfinLogin{}, fmt.Errorf("finish quick connect: %w", err)
	}

	return describeJellyfin(ctx, q.client, &login, q.url, q.deviceID)
}

// check asks once whether the user approved the code, within the API timeout.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - bool: whether the code was approved.
//   - error: the call failure.
func (q *JellyfinQuickConnect) check(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	approved, err := q.client.CheckQuickConnect(ctx, &q.qc)
	if err != nil {
		return false, fmt.Errorf("check quick connect: %w", err)
	}

	return approved, nil
}

// describeJellyfin completes a login with what the server says about itself.
//
// Parameters:
//   - ctx: bounds the call.
//   - jf: the client, signed in.
//   - login: the token and the user.
//   - rawURL: the server address.
//   - deviceID: the device the token is tied to.
//
// Returns:
//   - JellyfinLogin: the login.
//   - error: the call failure.
func describeJellyfin(
	ctx context.Context, jf *jellyfin.Client, login *jellyfin.Login, rawURL, deviceID string,
) (JellyfinLogin, error) {
	info, err := jf.Info(ctx)
	if err != nil {
		return JellyfinLogin{}, fmt.Errorf("describe server: %w", err)
	}

	return JellyfinLogin{Login: *login, Server: info, URL: rawURL, DeviceID: deviceID}, nil
}

// jellyfinFields returns the credential fields of a login: the access token alone.
//
// Parameters:
//   - login: the login.
//
// Returns:
//   - map[string]secrets.Secret: the fields.
func jellyfinFields(login *JellyfinLogin) map[string]secrets.Secret {
	return map[string]secrets.Secret{FieldJellyfinToken: login.Login.Token}
}
