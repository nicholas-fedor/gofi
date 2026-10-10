// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobblecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"text/tabwriter"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Options holds what the scrobble commands reach the outside world through.
type Options struct {
	// Secrets opens the credential store the user chose.
	Secrets func(ctx context.Context) (secrets.Store, error)
	// Ask asks for the credentials, without echo.
	Ask secrets.Asker
	// HTTP sends requests to the services.
	HTTP *http.Client
	// Endpoints names the services' API roots, usually [scrobble.DefaultEndpoints].
	Endpoints scrobble.Endpoints
}

// columnGap is the space between the columns of the status.
const columnGap = 2

// ErrNoAnswer is returned when a credential the user gave is empty.
var ErrNoAnswer = errors.New("nothing was entered")

// LoginLastfm links Last.fm with the user's own API account: it asks for the API key and the
// shared secret, prints the page where the user allows gofi, waits for the user, then fetches
// the session key. Nothing is stored unless Last.fm hands out the session.
//
// Parameters:
//   - ctx: bounds the questions, the calls and the writes.
//   - out: where the page and the result go.
//   - sess: the session, whose database records the link.
//   - opts: the secrets store, the prompt, the HTTP client and the API root.
//
// Returns:
//   - error: [ErrNoAnswer], a refusal matching [lastfm.ErrSignIn] or [lastfm.ErrNotAllowed], or the
//     failure.
func LoginLastfm(ctx context.Context, out io.Writer, sess *session.Session, opts *Options) error {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	key, err := ask(ctx, opts.Ask, "Last.fm API key: ")
	if err != nil {
		return err
	}

	secret, err := ask(ctx, opts.Ask, "Last.fm shared secret: ")
	if err != nil {
		return err
	}

	client, err := lastfm.New(opts.Endpoints.Lastfm, key, secret, opts.HTTP)
	if err != nil {
		return fmt.Errorf("last.fm: %w", err)
	}

	token, err := client.Token(ctx)
	if err != nil {
		return fmt.Errorf("log in to Last.fm: %w", err)
	}

	// The page carries the API key, so only this prompt reveals it, and never a log.
	err = write(out, "Open this page and allow gofi to scrobble:\n  %s\n", client.AuthorizeURL(token).Reveal())
	if err != nil {
		return err
	}

	_, err = opts.Ask("Press Enter once gofi is allowed: ")(ctx)
	if err != nil {
		return fmt.Errorf("wait for Last.fm: %w", err)
	}

	signedIn, err := client.Session(ctx, token)
	if err != nil {
		return fmt.Errorf("log in to Last.fm: %w", err)
	}

	err = scrobble.LinkLastfm(ctx, sess.Store, store, key, secret, signedIn.Key, signedIn.User)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return write(out, "Linked Last.fm as %s.\n", signedIn.User)
}

// LoginListenBrainz links ListenBrainz: it asks for the user token, checks it with
// ListenBrainz and stores it. Nothing is stored unless ListenBrainz takes the token.
//
// Parameters:
//   - ctx: bounds the question, the check and the writes.
//   - out: where the result goes.
//   - sess: the session, whose database records the link.
//   - opts: the secrets store, the prompt, the HTTP client and the API root.
//
// Returns:
//   - error: [ErrNoAnswer], [listenbrainz.ErrBadToken], or the failure.
func LoginListenBrainz(ctx context.Context, out io.Writer, sess *session.Session, opts *Options) error {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	token, err := ask(ctx, opts.Ask, "ListenBrainz user token: ")
	if err != nil {
		return err
	}

	client, err := listenbrainz.New(opts.Endpoints.ListenBrainz, opts.HTTP)
	if err != nil {
		return fmt.Errorf("listenbrainz: %w", err)
	}

	user, err := client.Validate(ctx, token)
	if err != nil {
		return fmt.Errorf("log in to ListenBrainz: %w", err)
	}

	err = scrobble.LinkListenBrainz(ctx, sess.Store, store, token, user)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return write(out, "Linked ListenBrainz as %s.\n", user)
}

// Logout unlinks a service: its credentials leave the secrets store, and the plays waiting for
// it are dropped.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result goes.
//   - sess: the session, whose database holds the link and the plays.
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
//   - opts: the secrets store.
//
// Returns:
//   - error: [scrobble.ErrUnknownService] before the store opens, or the failure.
func Logout(ctx context.Context, out io.Writer, sess *session.Session, service string, opts *Options) error {
	if !slices.Contains([]string{scrobble.ListenBrainz, scrobble.Lastfm}, service) {
		return fmt.Errorf("%w: %q", scrobble.ErrUnknownService, service)
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	err = scrobble.Unlink(ctx, sess.Store, store, service)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return write(out, "Logged out of %s.\n", service)
}

// Status writes one line per service: its name, the account it is linked to, whether its
// setting is on, and how many plays wait for it. It reads only the database, so it never asks
// for the secrets file's passphrase, and it shows no credential.
//
// Parameters:
//   - ctx: bounds the reads.
//   - out: where the status goes.
//   - sess: the session.
//
// Returns:
//   - error: the read or write failure.
func Status(ctx context.Context, out io.Writer, sess *session.Session) error {
	statuses, err := scrobble.Statuses(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for _, status := range statuses {
		on, readErr := sess.Settings.Bool(ctx, "scrobble."+status.Service)
		if readErr != nil {
			return fmt.Errorf("read scrobble setting: %w", readErr)
		}

		_, err = fmt.Fprintf(table, "%s\t%s\t%s\t%d queued\n", status.Service, account(&status),
			map[bool]string{true: "on", false: "off"}[on], status.Queued)
		if err != nil {
			return fmt.Errorf("write status: %w", err)
		}
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("write status: %w", err)
	}

	return nil
}

// account describes what a service is linked to.
//
// Parameters:
//   - status: the service's status.
//
// Returns:
//   - string: linked as the account, not linked, or each server's own sign-in for the servers.
func account(status *scrobble.Status) string {
	switch {
	case status.Service == scrobble.Servers:
		return "each server's own sign-in"
	case status.Linked:
		return "linked as " + status.User
	default:
		return "not linked"
	}
}

// ask asks one question and refuses an empty answer.
//
// Parameters:
//   - ctx: bounds the question.
//   - asker: asks it.
//   - label: the question.
//
// Returns:
//   - secrets.Secret: the answer.
//   - error: [ErrNoAnswer], or the prompt failure.
func ask(ctx context.Context, asker secrets.Asker, label string) (secrets.Secret, error) {
	answer, err := asker(label)(ctx)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("ask %s%w", label, err)
	}

	if answer.Empty() {
		return secrets.Secret{}, fmt.Errorf("%s%w", label, ErrNoAnswer)
	}

	return answer, nil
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
