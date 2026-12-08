// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// errTestWhileRunning is returned by source test for a SoundCloud source while gofi runs. The test
// renews the sign-in, which spends the refresh token the running gofi has.
var errTestWhileRunning = errors.New("already running: a SoundCloud test renews its sign-in, so quit gofi first")

// testSource opens the session that "source test" needs and tests the source, logging in with its
// stored credentials. For a source whose check writes nothing, the session is read-only, which
// works alongside a running gofi. A source whose check renews its sign-in, as a SoundCloud
// source's does, stores the new credential. Its session holds the instance lock for that write,
// and the test is refused while gofi runs, since the running gofi could spend the same credential.
//
// Parameters:
//   - cmd: the running command, whose context bounds the sessions and the calls and whose output
//     takes the result.
//   - rootFlags: the root flags, whose data directory names the sessions.
//   - name: the source name.
//   - optsFor: builds the options for a session.
//
// Returns:
//   - error: a refusal of a renewing test while gofi runs, [accounts.ErrNoAccount], a login or
//     other failure of the test, or the session's failure.
func testSource(
	cmd *cobra.Command, rootFlags *root.Flags, name string, optsFor func(sess *session.Session) *options,
) error {
	locks := false

	err := owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
		opts := optsFor(sess)

		acct, findErr := accounts.Find(cmd.Context(), sess.Store, name)
		if findErr == nil && accounts.DeclarationOf(acct.Kind, opts.managerFor(sess)).RenewsOnCheck {
			locks = true

			return nil
		}

		return testAccount(cmd.Context(), cmd.OutOrStdout(), sess, name, opts)
	})(cmd, nil)
	if err != nil || !locks {
		return err
	}

	return owner.Locking(rootFlags, errTestWhileRunning,
		func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return testAccount(cmd.Context(), cmd.OutOrStdout(), sess, name, optsFor(sess))
		},
	)(cmd, nil)
}

// testAccount logs in to a source with its stored credentials through the accounts manager. A
// check that renews a credential writes nothing, unless the kind's check spends the credential it
// signs in with. When the sign-in of a server of a kind that signs in by linking, such as Plex, is
// refused, the failure gives the commands that link it again. When a source of a kind that signs
// in again with --sign-in, such as YouTube or SoundCloud, needs a new sign-in, the failure gives
// the command that signs it in again.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - sess: the session, read-only or not, and holding the instance lock for a renewing check.
//   - name: the source name.
//   - opts: the kinds, the secrets store and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrNoAccount], the store's failure, or the check's failure, worded for the
//     source's kind.
func testAccount(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *options) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	accts := opts.managerFor(sess)

	if len(acct.Fields) > 0 {
		// A store that does not open fails as itself, before the check.
		_, err = accts.OpenSecrets(ctx)
		if err != nil {
			return err
		}
	}

	found, err := accts.Check(ctx, acct.Key())

	return tested(out, &acct, new(accounts.DeclarationOf(acct.Kind, accts)), &found, err)
}

// tested reports the check of a source, as its kind's declaration words it. A kind whose edit
// takes --sign-in reports what the check read of the account. Any other kind reports the
// server's software.
//
// Parameters:
//   - out: where the result is reported.
//   - acct: the source.
//   - decl: the declaration of the source's kind.
//   - found: what the check found.
//   - err: the check's failure, or nil.
//
// Returns:
//   - error: the check's failure, worded for the source's kind, or the write failure.
func tested(
	out io.Writer, acct *accounts.Account, decl *accounts.Declaration, found *signin.Result, err error,
) error {
	if takesAny(decl, signInMethods) {
		return testedSignIn(out, acct, decl, found, err)
	}

	return testedServer(out, acct, decl, found, err)
}

// testedServer reports the check of a server, by the software it runs. When the sign-in of a
// server of a kind that signs in by linking, such as Plex, is refused, the failure gives the
// commands that link it again.
//
// Parameters:
//   - out: where the result is reported.
//   - acct: the source.
//   - decl: the declaration of the source's kind.
//   - found: what the check found.
//   - err: the check's failure, or nil.
//
// Returns:
//   - error: the check's failure as a failure to log in, or the write failure.
func testedServer(
	out io.Writer, acct *accounts.Account, decl *accounts.Declaration, found *signin.Result, err error,
) error {
	switch {
	case err == nil:
		return output.Line(out, "%s works (%s).\n", acct.Name, cmp.Or(found.Software, acct.Kind))
	case decl.Links() && errors.Is(err, source.ErrSignIn):
		return fmt.Errorf("log in to %s: %w (run gofi source remove %s, then gofi source add %s %s)", acct.Name,
			err, acct.Name, acct.Kind, acct.Name)
	default:
		return fmt.Errorf("log in to %s: %w", acct.Name, err)
	}
}

// testedSignIn reports the check of a source of a kind that signs in again with --sign-in, such
// as YouTube, whose yt-dlp runs, or SoundCloud, which renewed its sign-in. The report includes
// what the check read of the account.
//
// Parameters:
//   - out: where the result is reported.
//   - acct: the source.
//   - decl: the declaration of the source's kind.
//   - found: what the check found.
//   - err: the check's failure, or nil.
//
// Returns:
//   - error: [toolchain.ErrNoYtdlp] with what to do, a failure matching [source.ErrSignIn] that
//     says how to sign in again, the check's failure, or the write failure.
func testedSignIn(
	out io.Writer, acct *accounts.Account, decl *accounts.Declaration, found *signin.Result, err error,
) error {
	switch {
	case err == nil:
		return output.Line(out, "%s works (%s).\n", acct.Name, found.Summary)
	case errors.Is(err, toolchain.ErrNoYtdlp):
		return fmt.Errorf("test %s: %w (%s)", acct.Name, err, installYtdlp)
	case errors.Is(err, source.ErrSignIn):
		return fmt.Errorf("test %s: %w (%s)", acct.Name, err, signInAgainHint(acct, decl))
	default:
		return fmt.Errorf("test %s: %w", acct.Name, err)
	}
}

// signInAgainHint says how to sign a source in again once its sign-in is refused.
//
// A source whose test runs beside a running gofi signs in again on its card in gofi's Sources
// view too. A source whose test renews its sign-in was tested with gofi quit. Its hint gives
// "gofi source edit NAME --sign-in" alone.
//
// Parameters:
//   - acct: the source.
//   - decl: the declaration of the source's kind, which says whether its test renews the sign-in.
//
// Returns:
//   - string: the hint, naming the source.
func signInAgainHint(acct *accounts.Account, decl *accounts.Declaration) string {
	if decl.RenewsOnCheck {
		return fmt.Sprintf("sign in again with gofi source edit %s --sign-in", acct.Name)
	}

	return fmt.Sprintf("sign in again on its card in gofi's Sources view, or run gofi source edit %s --sign-in",
		acct.Name)
}
