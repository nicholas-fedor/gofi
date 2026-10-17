// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"text/tabwriter"

	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// Options holds what the source commands reach the outside world through.
type Options struct {
	// Secrets opens the credential store the user chose.
	Secrets func(ctx context.Context) (secrets.Store, error)
	// Ask asks for passwords and keys.
	Ask secrets.Asker
	// HTTP sends requests to servers.
	HTTP *http.Client
	// Connector builds the music servers [Test] logs in to.
	Connector accounts.Connector
	// Ytdlp finds the yt-dlp a YouTube source runs, such as [FindYtdlp].
	Ytdlp func() (Ytdlp, error)
	// YouTube builds the source of a YouTube account, such as [ConnectYouTube] does, with the
	// secrets store for a Google account, or nil.
	YouTube func(ctx context.Context, creds secrets.Store, acct *accounts.Account) (YouTube, error)
}

// SubsonicLogin is how a Subsonic source logs in.
type SubsonicLogin struct {
	// User is the account name, unused with an API key.
	User string
	// APIKey asks for an API key instead of a password.
	APIKey bool
}

// KindSubsonic names Subsonic-compatible sources, such as Navidrome.
const KindSubsonic = "subsonic"

// columnGap is the space between columns of the source list.
const columnGap = 2

// What the source commands say about a source's place in search.
const (
	// inSearch marks a source a search of every source asks.
	inSearch = "in search"
	// notInSearch marks a source a search of every source leaves out.
	notInSearch = "not in search"
)

// ErrNoUser is returned when a password login has no user name.
var ErrNoUser = errors.New("a user name is needed (pass --user, or --api-key to log in with a key)")

// OpenSecrets returns a function that opens the store the settings name and checks it, so
// commands fail before asking for anything when it is unavailable.
//
// Parameters:
//   - sess: the session with the settings and the data directory.
//   - ask: asks for the secrets file's passphrase.
//
// Returns:
//   - func(context.Context) (secrets.Store, error): opens the store.
func OpenSecrets(sess *session.Session, ask secrets.Asker) func(ctx context.Context) (secrets.Store, error) {
	return func(ctx context.Context) (secrets.Store, error) {
		return sess.Secrets(ctx, ask)
	}
}

// List writes one line per source: name, kind, address and user, then "not in search" for a
// source a search of every source leaves out.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//
// Returns:
//   - error: the query or write failure.
func List(ctx context.Context, out io.Writer, sess *session.Session) error {
	all, err := accounts.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if len(all) == 0 {
		return write(out, "No sources yet. Add one with gofi source add.\n")
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for _, acct := range all {
		line := acct.Name + "\t" + acct.Kind + "\t" + acct.URL + "\t" + acct.User
		if !acct.InSearch {
			line += "\t" + notInSearch
		}

		_, err = fmt.Fprintln(table, line)
		if err != nil {
			return fmt.Errorf("write sources: %w", err)
		}
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("write sources: %w", err)
	}

	return nil
}

// Remove deletes a source and its credentials, then drops its songs from the saved queue. A
// source whose credentials cannot be deleted stays, and so do its queued songs. A source with no
// credentials, such as YouTube with no account or with browser cookies, never opens the secrets
// store.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - sess: the session, which holds the instance lock, so no running gofi saves its queue.
//   - name: the source name.
//   - opts: the secrets store.
//
// Returns:
//   - error: [accounts.ErrNoAccount], or the secrets or database failure.
func Remove(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *Options) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	var store secrets.Store

	if len(acct.Fields) > 0 {
		store, err = opts.Secrets(ctx)
		if err != nil {
			return err
		}
	}

	err = accounts.Remove(ctx, sess.Store, store, &acct)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	err = resume.Forget(ctx, sess.Store, acct.Key())
	if err != nil {
		return fmt.Errorf("remove %s songs from the queue: %w", name, err)
	}

	return write(out, "Removed %s.\n", name)
}

// Test logs in to a source with its stored credentials, and writes nothing, so it runs on a
// read-only session alongside a running gofi. A Plex server token that plex.tv renews during the
// test serves the test alone and is not stored, and gofi renews it again the next time it signs
// in. A Plex server whose sign-in plex.tv no longer accepts names the commands that link it
// again. A SoundCloud source's test renews its sign-in and stores the refresh token that
// replaces the one spent, so its session holds the instance lock, as [TestSource] opens it.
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
//     matches [plex.ErrSignedOut], or the failure.
func Test(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *Options) error {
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

	server, err := opts.Connector.Connect(ctx, readOnlySecrets{store: store}, &acct, opts.HTTP)
	if err != nil {
		return fmt.Errorf("test %s: %w", name, err)
	}

	software, err := server.Describe(ctx)
	if errors.Is(err, plex.ErrSignedOut) {
		return fmt.Errorf("log in to %s: %w (run gofi source remove %s, then gofi source add plex %s)", name, err,
			name, name)
	}

	if err != nil {
		return fmt.Errorf("log in to %s: %w", name, err)
	}

	if software == "" {
		software = acct.Kind
	}

	return write(out, "%s works (%s).\n", name, software)
}

// write writes a formatted line.
//
// Parameters:
//   - out: where the text goes.
//   - format: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func write(out io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(out, format, args...)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}
