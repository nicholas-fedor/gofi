// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// addSoundCloud adds a SoundCloud source with the user's own app: it asks for the app's client ID
// and client secret on the terminal, prints the redirect address to register and the sign-in
// link, and finishes the sign-in when the browser reaches gofi's loopback listener, or with the
// address the browser ended on, pasted on the terminal.
//
// Parameters:
//   - ctx: bounds the questions, the sign-in and the writes.
//   - out: where the link and the result are reported.
//   - sess: the session, which holds the instance lock.
//   - name: the source's name, or "" for SoundCloud.
//   - login: where the sign-in listens and how long it waits.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName] or [accounts.ErrExists] before
//     anything is asked, a sign-in failure, or the database or secrets failure.
func addSoundCloud(
	ctx context.Context, out io.Writer, sess *session.Session, name string, login *soundCloudLogin, opts *options,
) error {
	if name == "" {
		name = soundcloud.Name
	}

	err := checkNewName(ctx, sess, name)
	if err != nil {
		return err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	id, secret, err := askClient(ctx, opts)
	if err != nil {
		return err
	}

	in := signin.Inputs{
		Text:    nil,
		Secrets: map[string]secrets.Secret{soundcloud.FieldClientID: id, soundcloud.FieldClientSecret: secret},
	}
	kind := soundcloud.Kind{Listen: listenOf(login), Base: opts.Overrides.SoundCloud}

	flow, err := kind.Begin(ctx, soundcloud.MethodApp, &in, nil, nil, opts.HTTP)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	defer func() { _ = flow.Close() }()

	prompt, err := startSoundCloud(ctx, flow)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	found, err := approveSoundCloud(ctx, out, flow, &prompt, login, opts)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	added, err := accounts.Record(ctx, sess.Store, store, accounts.KindSoundCloud, name, &found)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return output.Line(out, "Added %s (SoundCloud · %s). It shows in gofi from its next start.\n", name, added.User)
}

// listenOf returns the loopback address a sign-in listens on.
//
// Parameters:
//   - login: the login, or nil.
//
// Returns:
//   - string: login's address, or [soundcloud.ListenAddress].
func listenOf(login *soundCloudLogin) string {
	if login == nil || login.Listen == "" {
		return soundcloud.ListenAddress
	}

	return login.Listen
}
