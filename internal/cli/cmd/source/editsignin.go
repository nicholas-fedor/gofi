// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
)

// editSoundCloud signs a SoundCloud source in again, as source add soundcloud signs in. It uses
// the app the source keeps, or one asked for on the terminal when the store does not hold it. It
// stores the new sign-in in place.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the link is reported.
//   - sess: the session.
//   - acct: the source.
//   - change: whether the source signs in again.
//   - opts: the kinds, the secrets store, the prompt and the HTTP client.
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

	add := additionOf(accounts.KindSoundCloud)
	kept := signin.Inputs{Text: nil, Secrets: nil}

	flow, err := startAgain(ctx, add.kind, soundcloudkind.MethodApp, &kept, acct, store, opts)
	if err != nil {
		asked, askErr := askAgain(ctx, add, soundcloudkind.MethodApp, opts)
		if askErr != nil {
			return "", askErr
		}

		flow, err = startAgain(ctx, add.kind, soundcloudkind.MethodApp, asked, acct, store, opts)
		if err != nil {
			return "", fmt.Errorf("sign in to SoundCloud: %w", err)
		}
	}

	found, err := add.steps.take(ctx, out, flow, opts)
	if err != nil {
		return "", err
	}

	stored, err := accounts.RecordAgain(ctx, sess.Store, store, acct, &found)
	if err != nil {
		return "", err //nolint:wrapcheck // The accounts package says what failed.
	}

	return "SoundCloud · " + stored.User, nil
}

// editGoogle signs a YouTube source in to a Google account through the device flow, as source add
// youtube signs in. It uses the client a Google account keeps, or one asked for on the terminal.
// Then it stores the client and the refresh token for it, with the browser cookies it is to read.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the code is reported.
//   - sess: the session.
//   - acct: the source.
//   - in: the browser and profile the source is to read cookies from.
//   - opts: the kinds, the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: how the source reaches the account now.
//   - error: the failure of a sign-in not approved in time, a sign-in failure, or the database or
//     secrets failure.
func editGoogle(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, in *signin.Inputs,
	opts *options,
) (string, error) {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	add := additionOf(accounts.KindYouTube)

	flow, err := beginGoogleAgain(ctx, add, in, store, acct, opts)
	if err != nil {
		return "", err
	}

	found, err := add.steps.take(ctx, out, flow, opts)
	if err != nil {
		return "", youTubeFailed(acct.Name, youtubekind.MethodGoogle, err)
	}

	relinked, err := accounts.RecordAgain(ctx, sess.Store, store, acct, &found)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return youTubeSummary(&relinked)
}

// beginGoogleAgain starts signing a YouTube source in to a Google account again and takes the
// sign-in's first step. It uses the OAuth client the source keeps. For a source in another mode
// or a client the store does not hold, it uses one asked for on the terminal.
//
// Parameters:
//   - ctx: bounds the reads, the questions and the call.
//   - add: YouTube's addition, whose questions ask for the client.
//   - in: the browser and profile the source is to read cookies from.
//   - creds: the secrets store.
//   - acct: the account.
//   - opts: the kinds, the prompt and the HTTP client.
//
// Returns:
//   - signin.Flow: the sign-in, past its first step, which the caller takes on.
//   - error: the read, prompt or sign-in failure.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func beginGoogleAgain(
	ctx context.Context, add *addition, in *signin.Inputs, creds secrets.Store, acct *accounts.Account,
	opts *options,
) (signin.Flow, error) {
	login, err := youtubekind.LoginOf(acct)
	if err == nil && login.Google {
		flow, startErr := startAgain(ctx, add.kind, youtubekind.MethodGoogle, in, acct, creds, opts)

		switch {
		case startErr == nil:
			return flow, nil
		case !errors.Is(startErr, secrets.ErrNotFound):
			return nil, fmt.Errorf("sign in to Google: %w", startErr)
		default:
		}
	}

	asked, err := askAgain(ctx, add, youtubekind.MethodGoogle, opts)
	if err != nil {
		return nil, err
	}

	maps.Copy(asked.Text, in.Text)

	flow, err := startAgain(ctx, add.kind, youtubekind.MethodGoogle, asked, acct, creds, opts)
	if err != nil {
		return nil, fmt.Errorf("sign in to Google: %w", err)
	}

	return flow, nil
}

// askAgain asks on the terminal for the secrets a sign-in method declares, as source add asks for
// them. It is for a source signing in again whose kept credentials do not serve.
//
// Parameters:
//   - ctx: bounds the questions.
//   - add: the kind's addition, whose questions word them.
//   - method: the sign-in method.
//   - opts: the kinds and the prompt.
//
// Returns:
//   - *signin.Inputs: the inputs, with the secrets asked for.
//   - error: the kind's or the prompt's failure.
func askAgain(ctx context.Context, add *addition, method string, opts *options) (*signin.Inputs, error) {
	kind, err := opts.Connector.Kind(add.kind)
	if err != nil {
		return nil, err //nolint:wrapcheck // The accounts package says what failed.
	}

	declared, err := methodOf(kind.Methods(), method)
	if err != nil {
		return nil, err
	}

	given, err := askSecrets(ctx, declared, add.questions, "", opts)
	if err != nil {
		return nil, err
	}

	return &signin.Inputs{Text: map[string]string{}, Secrets: given}, nil
}

// startAgain starts signing a source in again and takes the sign-in's first step. That step must
// ask the user to act outside gofi. So a sign-in whose kept credentials do not serve fails before
// anything shows.
//
// Parameters:
//   - ctx: bounds the start.
//   - kind: the source's kind, such as [accounts.KindSoundCloud].
//   - method: the sign-in method.
//   - in: what the user gave, or none to use what the source keeps.
//   - acct: the source.
//   - creds: the secrets store with what the source keeps.
//   - opts: the kinds and the HTTP client.
//
// Returns:
//   - signin.Flow: the sign-in, past its first step, which the caller takes on, or nil on a
//     failure.
//   - error: the start's failure, such as credentials the store does not hold, or
//     [signin.ErrNeedsUser] for a first step that is no prompt.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func startAgain(
	ctx context.Context, kind, method string, in *signin.Inputs, acct *accounts.Account, creds secrets.Store,
	opts *options,
) (signin.Flow, error) {
	signer, err := opts.Connector.Kind(kind)
	if err != nil {
		return nil, err //nolint:wrapcheck // The accounts package says what failed.
	}

	flow, err := signer.Begin(ctx, method, in, acct, creds, opts.HTTP)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the sign-in.
	}

	step, err := flow.Next(ctx)

	prompt, ok := step.(signin.Prompt)
	if err == nil && !ok {
		err = signin.ErrNeedsUser
	}

	if err != nil {
		_ = flow.Close()

		return nil, err
	}

	return &primed{Flow: flow, first: prompt}, nil
}
