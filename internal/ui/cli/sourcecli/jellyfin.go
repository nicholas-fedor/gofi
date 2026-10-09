// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// deviceIDBytes is the size of a new Jellyfin device ID before hex encoding.
const deviceIDBytes = 16

// AddJellyfin logs in to a Jellyfin server and adds it as a source. The password is traded for
// an access token and dropped. Nothing is stored unless the server accepts the login.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - out: where the result is reported.
//   - sess: the session.
//   - name: the source name.
//   - rawURL: the server address.
//   - user: the user name.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrBadName] or [accounts.ErrReservedName] before anything is asked,
//     [ErrNoUser], a login failure such as [jellyfin.ErrBadCredentials], or the failure.
func AddJellyfin(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL, user string, opts *Options,
) error {
	err := accounts.CheckName(name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if user == "" {
		return ErrNoUser
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	password, err := opts.Ask("Password for " + user + ": ")(ctx)
	if err != nil {
		return fmt.Errorf("ask for password: %w", err)
	}

	deviceID, err := newDeviceID()
	if err != nil {
		return err
	}

	client, err := jellyfin.New(rawURL, deviceID, secrets.Secret{}, opts.HTTP)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	login, info, err := jellyfinLogin(ctx, client, user, password)
	if err != nil {
		return fmt.Errorf("log in to %s: %w", name, err)
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: remote.KindJellyfin, Name: name, URL: rawURL, User: user, Server: "jellyfin",
		Fields: nil, ID: 0, InSearch: true,
		Extra: map[string]string{remote.ExtraJellyfinUser: login.UserID, remote.ExtraJellyfinDevice: deviceID},
	}

	fields := map[string]secrets.Secret{remote.FieldJellyfinToken: login.Token}

	_, err = accounts.Add(ctx, sess.Store, store, &acct, fields)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (jellyfin %s).\n", name, info.Version)
}

// jellyfinLogin logs in and describes the server, within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - client: the server's client, without a token.
//   - user: the user name.
//   - password: the password.
//
// Returns:
//   - jellyfin.Login: the token and the user's ID.
//   - jellyfin.Server: the server's name and version.
//   - error: the login or call failure.
func jellyfinLogin(
	ctx context.Context, client *jellyfin.Client, user string, password secrets.Secret,
) (jellyfin.Login, jellyfin.Server, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	login, err := client.Login(ctx, user, password)
	if err != nil {
		return jellyfin.Login{}, jellyfin.Server{}, err //nolint:wrapcheck // The caller names the source.
	}

	info, err := client.Info(ctx)
	if err != nil {
		return jellyfin.Login{}, jellyfin.Server{}, err //nolint:wrapcheck // The caller names the source.
	}

	return login, info, nil
}

// newDeviceID returns a random device ID, which the server ties the token to.
//
// Returns:
//   - string: the ID.
//   - error: the random source failure.
func newDeviceID() (string, error) {
	var raw [deviceIDBytes]byte

	_, err := rand.Read(raw[:])
	if err != nil {
		return "", fmt.Errorf("make device ID: %w", err)
	}

	return "gofi-" + hex.EncodeToString(raw[:]), nil
}
