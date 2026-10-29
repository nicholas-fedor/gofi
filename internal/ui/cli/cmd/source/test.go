// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// readOnlySecrets lends source test the stored credentials without letting it change them. So
// the test writes nothing, alongside a running gofi or not. A credential the server's sign-in
// renews, such as the Plex server token plex.tv hands out again, serves the test from memory. It
// is not stored, and gofi renews it again the next time it signs in. A delete is refused.
type readOnlySecrets struct {
	// store holds the credentials.
	store secrets.Store
}

var (
	// errTestWhileRunning is returned by source test for a SoundCloud source while gofi runs: the
	// test renews the sign-in, which spends the refresh token the running gofi holds.
	errTestWhileRunning = errors.New("already running: a SoundCloud test renews its sign-in, so quit gofi first")
	// errChangesNoCredential is returned by a delete through the credentials source test reads.
	errChangesNoCredential = errors.New("source test changes no credential")
)

// The test reads the credentials through the secrets store's methods.
var _ secrets.Store = readOnlySecrets{store: nil}

// Check reports whether the store can be used now.
//
// Parameters:
//   - ctx: bounds the check.
//
// Returns:
//   - error: [secrets.ErrUnavailable], or the store's failure.
func (r readOnlySecrets) Check(ctx context.Context) error {
	return r.store.Check(ctx) //nolint:wrapcheck // The store's errors say what failed.
}

// Delete refuses, because source test changes no credential.
//
// Parameters:
//   - _: the context, which a refusal does not need.
//   - _: the item, which stays.
//
// Returns:
//   - error: a refusal saying source test changes no credential.
func (readOnlySecrets) Delete(_ context.Context, _ string) error {
	return errChangesNoCredential
}

// Get returns a stored credential.
//
// Parameters:
//   - ctx: bounds the read.
//   - item: the item name.
//
// Returns:
//   - secrets.Secret: the value.
//   - error: [secrets.ErrNotFound], or the store's failure.
func (r readOnlySecrets) Get(ctx context.Context, item string) (secrets.Secret, error) {
	return r.store.Get(ctx, item) //nolint:wrapcheck // The store's errors say what failed.
}

// Set keeps nothing, so a credential the sign-in renews during the test serves the test alone.
//
// Parameters:
//   - _: the context, which keeping nothing does not need.
//   - _: the item, which keeps its stored value.
//   - _: the renewed value, which is not stored.
//
// Returns:
//   - error: always nil.
func (readOnlySecrets) Set(_ context.Context, _ string, _ secrets.Secret) error {
	return nil
}

// testSource opens the session source test needs and tests the source, logging in with its stored
// credentials. For every source but SoundCloud, the session is read-only, which works alongside a
// running gofi. A SoundCloud source's test renews its sign-in and stores the new refresh token. So
// its session holds the instance lock. It is refused while gofi runs, since the running gofi could
// spend the same token.
//
// Parameters:
//   - cmd: the running command, whose context bounds the sessions and the calls and whose output
//     takes the result.
//   - rootFlags: the root flags, whose data directory names the sessions.
//   - name: the source name.
//   - optsFor: builds the options for a session.
//
// Returns:
//   - error: a refusal of a SoundCloud test while gofi runs, [accounts.ErrNoAccount], a login or
//     other failure of the test, or the session's failure.
func testSource(
	cmd *cobra.Command, rootFlags *root.Flags, name string, optsFor func(sess *session.Session) *options,
) error {
	locks := false

	err := owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
		acct, findErr := accounts.Find(cmd.Context(), sess.Store, name)
		if findErr == nil && acct.Kind == accounts.KindSoundCloud {
			locks = true

			return nil
		}

		return testAccount(cmd.Context(), cmd.OutOrStdout(), sess, name, optsFor(sess))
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

// testAccount logs in to a source with its stored credentials and writes nothing. So it runs on a
// read-only session alongside a running gofi. A Plex server token that plex.tv renews during the
// test serves the test alone. It is not stored, and gofi renews it again the next time it signs
// in. A Plex server whose sign-in plex.tv no longer accepts names the commands that link it
// again. A SoundCloud source's test renews its sign-in and stores the refresh token that replaces
// the one spent. So the command opens its session holding the instance lock.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - sess: the session, read-only or not, and holding the instance lock for SoundCloud.
//   - name: the source name.
//   - opts: the secrets store and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrNoAccount], a login failure, which for a Plex sign-in plex.tv refused
//     matches [plexkind.ErrSignedOut], or the failure.
func testAccount(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *options) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	switch acct.Kind {
	case accounts.KindYouTube:
		return testYouTube(ctx, out, &acct, opts)
	case accounts.KindSoundCloud:
		return testSoundCloud(ctx, out, &acct, opts)
	default:
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	found, err := opts.Connector.Check(ctx, readOnlySecrets{store: store}, &acct, opts.HTTP)
	if errors.Is(err, plexkind.ErrSignedOut) {
		return fmt.Errorf("log in to %s: %w (run gofi source remove %s, then gofi source add plex %s)", name, err,
			name, name)
	}

	if err != nil {
		return fmt.Errorf("log in to %s: %w", name, err)
	}

	software := cmp.Or(found.Software, acct.Kind)

	return output.Line(out, "%s works (%s).\n", name, software)
}

// testYouTube checks a YouTube source through its kind: yt-dlp runs, and with an account, the
// account's playlists list. A Google account's credentials are read without being changed.
//
// Parameters:
//   - ctx: bounds the check.
//   - out: where the result is reported.
//   - acct: the source.
//   - opts: the kinds, and opens the secrets store for a Google account.
//
// Returns:
//   - error: [youtubekind.ErrNoYtdlp] with what to do, a failure matching [source.ErrSignIn] that
//     names the commands that sign in again, or the check's failure.
func testYouTube(ctx context.Context, out io.Writer, acct *accounts.Account, opts *options) error {
	var creds secrets.Store

	if len(acct.Fields) > 0 {
		store, err := opts.Secrets(ctx)
		if err != nil {
			return err
		}

		creds = readOnlySecrets{store: store}
	}

	found, err := opts.Connector.Check(ctx, creds, acct, opts.HTTP)

	switch {
	case err == nil:
		return output.Line(out, "%s works (%s).\n", acct.Name, found.Summary)
	case errors.Is(err, youtubekind.ErrNoYtdlp):
		return fmt.Errorf("test %s: %w (install yt-dlp, then try again)", acct.Name, err)
	case errors.Is(err, source.ErrSignIn):
		return fmt.Errorf("test %s: %w (sign in again on its card in gofi's Sources view, or run gofi "+
			"source edit %s --google)", acct.Name, err, acct.Name)
	default:
		return fmt.Errorf("test %s: %w", acct.Name, err)
	}
}

// testSoundCloud checks a SoundCloud source. It renews the sign-in, which spends the stored
// refresh token and stores the new one. So the caller holds the instance lock. Then it reads the
// account's username and how many playlists it lists.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - acct: the account.
//   - opts: the secrets store and the HTTP client.
//
// Returns:
//   - error: the sign-in's failure, which names the command that signs in again.
func testSoundCloud(ctx context.Context, out io.Writer, acct *accounts.Account, opts *options) error {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	found, err := opts.Connector.Check(ctx, store, acct, opts.HTTP)
	if err == nil {
		return output.Line(out, "%s works (%s).\n", acct.Name, found.Summary)
	}

	if errors.Is(err, source.ErrSignIn) {
		return fmt.Errorf("test %s: %w (sign in again with gofi source edit %s --sign-in)", acct.Name, err,
			acct.Name)
	}

	return fmt.Errorf("test %s: %w", acct.Name, err)
}
