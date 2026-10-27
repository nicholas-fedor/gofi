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
)

// editSoundCloud signs a SoundCloud source in again with the app it keeps, or with one asked for
// on the terminal when the store does not hold it, and stores the new sign-in in place.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the link is reported.
//   - sess: the session.
//   - acct: the source.
//   - change: whether the source signs in again.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: what the source signs in as, for the result, or "" when only the name changes.
//   - error: the sign-in, database or secrets failure.
func editSoundCloud(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit, opts *options,
) (string, error) {
	if !change.SignIn {
		return "", nil
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	kind := soundcloud.Kind{Listen: soundcloud.ListenAddress, Base: opts.Overrides.SoundCloud}
	kept := signin.Inputs{Text: nil, Secrets: nil}

	flow, prompt, err := beginSoundCloud(ctx, kind, &kept, acct, store, opts)
	if err != nil {
		id, secret, askErr := askClient(ctx, opts)
		if askErr != nil {
			return "", askErr
		}

		asked := signin.Inputs{
			Text:    nil,
			Secrets: map[string]secrets.Secret{soundcloud.FieldClientID: id, soundcloud.FieldClientSecret: secret},
		}

		flow, prompt, err = beginSoundCloud(ctx, kind, &asked, acct, store, opts)
		if err != nil {
			return "", fmt.Errorf("sign in to SoundCloud: %w", err)
		}
	}

	defer func() { _ = flow.Close() }()

	found, err := approveSoundCloud(ctx, out, flow, &prompt, &soundCloudLogin{Listen: "", Wait: 0}, opts)
	if err != nil {
		return "", err
	}

	stored, err := accounts.RecordAgain(ctx, sess.Store, store, acct, &found)
	if err != nil {
		return "", err //nolint:wrapcheck // The accounts package says what failed.
	}

	return "SoundCloud · " + stored.User, nil
}

// beginSoundCloud starts signing a SoundCloud source in again with the app in gives, or the app
// the store keeps for it when in gives none, and takes the sign-in's first step.
//
// Parameters:
//   - ctx: bounds the start.
//   - kind: the SoundCloud kind.
//   - in: the app, or none.
//   - acct: the source.
//   - store: the secrets store with the source's app.
//   - opts: the HTTP client.
//
// Returns:
//   - signin.Flow: the sign-in, which the caller closes, or nil on a failure.
//   - signin.Prompt: its first step.
//   - error: the start's failure, such as an app the store does not hold.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func beginSoundCloud(
	ctx context.Context, kind soundcloud.Kind, in *signin.Inputs, acct *accounts.Account, store secrets.Store,
	opts *options,
) (signin.Flow, signin.Prompt, error) {
	flow, err := kind.Begin(ctx, soundcloud.MethodApp, in, acct, store, opts.HTTP)
	if err != nil {
		return nil, signin.Prompt{}, err //nolint:wrapcheck // The caller names the source.
	}

	prompt, err := startSoundCloud(ctx, flow)
	if err != nil {
		_ = flow.Close()

		return nil, signin.Prompt{}, err
	}

	return flow, prompt, nil
}
