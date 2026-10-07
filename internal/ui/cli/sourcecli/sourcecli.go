// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// Options holds what the source commands reach the outside world through.
type Options struct {
	// Secrets opens the credential store the user chose.
	Secrets func(ctx context.Context) (secrets.Store, error)
	// Ask asks for passwords and keys.
	Ask secrets.Asker
	// HTTP sends requests to servers.
	HTTP *http.Client
	// Progress shows a running count during long operations, or nil for none. It should be a
	// terminal, since each update overwrites the line.
	Progress io.Writer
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

// Output layout.
const (
	// columnGap is the space between columns of the source list.
	columnGap = 2
	// digitGroup is how many digits sit between the commas of a count.
	digitGroup = 3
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

// AddSubsonic logs in to a Subsonic server and adds it as a source. The password is turned
// into a salted token and dropped. Nothing is stored unless the server accepts the login.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - out: where the result is reported.
//   - sess: the session.
//   - name: the source name.
//   - rawURL: the server address.
//   - login: the user name, or an API key login.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: [ErrNoUser], a login failure such as [subsonic.ErrBadCredentials], or the failure.
func AddSubsonic(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL string, login SubsonicLogin,
	opts *Options,
) error {
	if !login.APIKey && login.User == "" {
		return ErrNoUser
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	auth, err := subsonicAuth(ctx, login, opts.Ask)
	if err != nil {
		return err
	}

	client, err := subsonic.New(rawURL, auth, opts.HTTP)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	server, err := ping(ctx, client)
	if err != nil {
		return fmt.Errorf("log in to %s: %w", name, err)
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: KindSubsonic, Name: name, URL: rawURL, User: auth.User, Server: server.Type,
		SyncedScan: "", Extra: nil, Fields: nil, ID: 0,
	}

	_, err = accounts.Add(ctx, sess.Store, store, &acct, auth.Fields())
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (%s).\n", name, describe(&server))
}

// List writes one line per source: name, kind, address and user.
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
		_, err = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", acct.Name, acct.Kind, acct.URL, acct.User)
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

// Remove deletes a source and its credentials.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - sess: the session.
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

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	err = accounts.Remove(ctx, sess.Store, store, &acct)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	err = library.DropSource(ctx, sess.Store, acct.ID)
	if err != nil {
		return fmt.Errorf("remove %s songs: %w", name, err)
	}

	return write(out, "Removed %s.\n", name)
}

// Sync copies the songs of one source, or of every source when name is "", into the library.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where each source's song count is reported.
//   - sess: the session.
//   - name: the source name, or "" for all.
//   - opts: the secrets store and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrNoAccount], or the failures of the sources that did not sync, joined.
func Sync(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *Options) error {
	targets, err := chosen(ctx, sess, name)
	if err != nil {
		return err
	}

	if len(targets) == 0 {
		return write(out, "No sources yet. Add one with gofi source add.\n")
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	var errs []error

	for i := range targets {
		acct := &targets[i]

		report, syncErr := remote.Sync(ctx, sess.Store, store, acct, opts.HTTP, progressLine(opts.Progress, acct.Name))
		clearLine(opts.Progress)

		if syncErr != nil {
			errs = append(errs, syncErr)

			continue
		}

		err = write(out, "%s\n", summary(acct.Name, &report))
		if err != nil {
			return err
		}
	}

	return errors.Join(errs...)
}

// Test logs in to a source with its stored credentials.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - sess: the session.
//   - name: the source name.
//   - opts: the secrets store and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrNoAccount], a login failure, or the failure.
func Test(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *Options) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	fields, err := accounts.Credentials(ctx, store, &acct)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	auth, err := subsonic.AuthFromFields(acct.User, fields)
	if err != nil {
		return fmt.Errorf("test %s: %w", name, err)
	}

	client, err := subsonic.New(acct.URL, auth, opts.HTTP)
	if err != nil {
		return fmt.Errorf("test %s: %w", name, err)
	}

	server, err := ping(ctx, client)
	if err != nil {
		return fmt.Errorf("log in to %s: %w", name, err)
	}

	return write(out, "%s works (%s).\n", name, describe(&server))
}

// summary describes a finished sync.
//
// Parameters:
//   - name: the source name.
//   - report: what the sync did.
//
// Returns:
//   - string: such as "home: 98,765 songs (12 added, 3 updated, 0 removed)".
func summary(name string, report *remote.SyncReport) string {
	res := &report.Result
	if report.UpToDate {
		return fmt.Sprintf("%s: up to date, %s songs", name, thousands(res.Total))
	}

	return fmt.Sprintf("%s: %s songs (%s added, %s updated, %s removed)", name, thousands(res.Total),
		thousands(res.Added), thousands(res.Updated), thousands(res.Removed))
}

// progressLine returns a progress callback that rewrites one line of out with the count.
//
// Parameters:
//   - out: the terminal, or nil for no progress.
//   - name: the source name.
//
// Returns:
//   - remote.Progress: the callback, or nil when out is nil.
func progressLine(out io.Writer, name string) remote.Progress {
	if out == nil {
		return nil
	}

	return func(fetched int) {
		_, _ = fmt.Fprintf(out, "\r%s: fetched %s songs", name, thousands(fetched))
	}
}

// clearLine erases the progress line.
//
// Parameters:
//   - out: the terminal, or nil.
func clearLine(out io.Writer) {
	if out != nil {
		_, _ = io.WriteString(out, "\r\x1b[K") //nolint:errcheck // Progress output is best effort.
	}
}

// thousands formats n with commas between groups of three digits.
//
// Parameters:
//   - n: a count, zero or more.
//
// Returns:
//   - string: such as "98,765".
func thousands(n int) string {
	digits := strconv.Itoa(n)
	out := make([]byte, 0, len(digits)+len(digits)/digitGroup)

	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%digitGroup == 0 {
			out = append(out, ',')
		}

		out = append(out, digits[i])
	}

	return string(out)
}

// chosen returns the named source, or every source when name is "".
//
// Parameters:
//   - ctx: bounds the query.
//   - sess: the session.
//   - name: the source name, or "".
//
// Returns:
//   - []accounts.Account: the sources.
//   - error: [accounts.ErrNoAccount], or the query failure.
func chosen(ctx context.Context, sess *session.Session, name string) ([]accounts.Account, error) {
	if name == "" {
		return accounts.List(ctx, sess.Store) //nolint:wrapcheck // accounts errors already say what failed.
	}

	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return []accounts.Account{acct}, nil
}

// subsonicAuth asks for the password or API key and builds the credentials.
//
// Parameters:
//   - ctx: bounds the question.
//   - login: the user name, or an API key login.
//   - ask: asks the question.
//
// Returns:
//   - subsonic.Auth: the credentials.
//   - error: the prompt failure.
func subsonicAuth(ctx context.Context, login SubsonicLogin, ask secrets.Asker) (subsonic.Auth, error) {
	if login.APIKey {
		key, err := ask("API key: ")(ctx)
		if err != nil {
			return subsonic.Auth{}, fmt.Errorf("ask for API key: %w", err)
		}

		return subsonic.APIKeyAuth(key), nil
	}

	password, err := ask("Password for " + login.User + ": ")(ctx)
	if err != nil {
		return subsonic.Auth{}, fmt.Errorf("ask for password: %w", err)
	}

	auth, err := subsonic.TokenAuth(login.User, password)
	if err != nil {
		return subsonic.Auth{}, fmt.Errorf("log in: %w", err)
	}

	return auth, nil
}

// describe names the server software and version.
//
// Parameters:
//   - server: what the ping reported.
//
// Returns:
//   - string: such as "navidrome 0.53.3", or "Subsonic API 1.16.1" when the server does not say.
func describe(server *subsonic.Server) string {
	if server.Type == "" {
		return "Subsonic API " + server.API
	}

	if server.Version == "" {
		return server.Type
	}

	return server.Type + " " + server.Version
}

// ping checks a server within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - client: the server's client.
//
// Returns:
//   - subsonic.Server: what the server reports.
//   - error: the ping failure.
func ping(ctx context.Context, client *subsonic.Client) (subsonic.Server, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	server, err := client.Ping(ctx)
	if err != nil {
		return subsonic.Server{}, err //nolint:wrapcheck // The callers name the source.
	}

	return server, nil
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
