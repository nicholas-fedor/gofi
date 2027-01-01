// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// resolver finds the sender of each service, with its credentials read afresh each time from the
// store the secrets holder holds then.
type resolver struct {
	// deps reaches the database, the secrets store, and the network.
	deps *Deps
}

// serverSender reports to the music server the plays of its own tracks.
type serverSender struct {
	// server takes the plays of its own tracks.
	server source.Reporter
	// library is the revision at which the source began to give the server's library to its user. A play of a
	// lower revision is of another server or another user's, and never goes.
	library int64
}

var _ scrobble.Sender = serverSender{server: nil, library: 0}

var (
	// errNotLinked is matched for a service that is not linked or whose credentials are missing,
	// which is skipped without a log entry.
	errNotLinked = errors.New("not linked")
	// errGone is returned for a server whose source was removed, so its plays can never go.
	errGone = fmt.Errorf("%w: the music server was removed", scrobble.ErrRejected)
	// errNotConnected is returned for a server gofi has not connected, whose plays wait.
	errNotConnected = errors.New("the music server is not connected")
	// errPaused is returned for a service that refused the sign-in. Its plays wait for a new
	// login, and the failure is not logged.
	errPaused = errors.New("waits for a new sign-in")
)

// newResolver returns a resolver.
//
// Parameters:
//   - deps: the scrobbler's dependencies.
//
// Returns:
//   - *resolver: the resolver.
func newResolver(deps *Deps) *resolver {
	return &resolver{deps: deps}
}

// credentials reads a linked service's credentials.
//
// Parameters:
//   - ctx: bounds the reads.
//   - service: the service.
//   - items: the items to read.
//
// Returns:
//   - []secrets.Secret: the credentials, in the order of items.
//   - error: a failure that skips the service with no log entry, or the secrets failure. The
//     service is skipped when it lacks its link or a credential, or refused the sign-in.
func (r *resolver) credentials(ctx context.Context, service string, items ...string) ([]secrets.Secret, error) {
	state, err := scrobble.LinkOf(ctx, r.deps.Store, service)
	if err != nil {
		return nil, err //nolint:wrapcheck // The links say what they read.
	}

	switch state {
	case scrobble.LinkNone:
		return nil, errNotLinked
	case scrobble.LinkRefused:
		return nil, errPaused
	default:
	}

	creds, err := r.deps.Secrets.Open(ctx)
	if err != nil {
		return nil, fmt.Errorf("open secrets: %w", err)
	}

	values := make([]secrets.Secret, 0, len(items))

	for _, item := range items {
		value, getErr := creds.Get(ctx, item)
		if errors.Is(getErr, secrets.ErrNotFound) {
			return nil, fmt.Errorf("%w: %s credentials are missing (log in again)", errNotLinked, service)
		}

		if getErr != nil {
			return nil, fmt.Errorf("read %s credentials: %w", service, getErr)
		}

		values = append(values, value)
	}

	return values, nil
}

// sender returns the sender of a linked service by its name, or of a music server by its source
// key.
//
// Parameters:
//   - ctx: bounds the reads.
//   - name: the service's name, or the server's source key.
//
// Returns:
//   - scrobble.Sender: the sender.
//   - error: a failure that skips the service without a log entry when it is not linked, a refusal
//     for a removed music server, or the secrets or connection failure. The plays of a removed
//     server can never go.
//
//nolint:ireturn // Each service has its own sender.
func (r *resolver) sender(ctx context.Context, name string) (scrobble.Sender, error) {
	service, ok := r.deps.service(name)
	if !ok {
		return r.server(ctx, name)
	}

	values, err := r.credentials(ctx, name, service.Items()...)
	if err != nil {
		return nil, err
	}

	return service.Open(values, r.deps.HTTP) //nolint:wrapcheck // Each service names itself.
}

// server returns the sender of the music server with a source key.
//
// That is the reporter of the server gofi connected for the source. The sources are listed each
// time, which stops the reports to a removed server. A server gofi has not connected keeps its
// plays waiting.
//
// Parameters:
//   - ctx: bounds the reads.
//   - key: the source key, such as subsonic:3.
//
// Returns:
//   - serverSender: the sender.
//   - error: a refusal for a removed source, whose plays can never go, a failure that keeps the
//     plays waiting for a source gofi has not connected, or the read failure.
func (r *resolver) server(ctx context.Context, key string) (serverSender, error) {
	// The server and the revision its library began at come from one read, because an edit must never pair one
	// server with the revision of another.
	reporter, library := r.deps.Players.Reporter(key)
	_, err := accounts.ByKey(ctx, r.deps.Store.Read(), key)

	switch {
	case errors.Is(err, accounts.ErrNoAccount):
		return serverSender{}, fmt.Errorf("%w: %s", errGone, key)
	case err != nil:
		return serverSender{}, err //nolint:wrapcheck // accounts errors already say what failed.
	case reporter == nil:
		return serverSender{}, fmt.Errorf("%w: %s", errNotConnected, key)
	default:
		return serverSender{server: reporter, library: library}, nil
	}
}

// Playing shows the play as playing now on the server. A play streamed before the source's library changed
// shows nowhere.
//
// Parameters:
//   - ctx: bounds the calls.
//   - play: the play.
//
// Returns:
//   - error: the call failure.
func (s serverSender) Playing(ctx context.Context, play *scrobble.Play) error {
	if s.outdated(play) {
		return nil
	}

	err := s.server.ReportPlaying(ctx, reported(play, 0))
	if err != nil {
		return fmt.Errorf("now playing: %w", err)
	}

	return nil
}

// Submit adds each play to the server's play counts, one call each. It drops a track the server does
// not have, and a play streamed before the source's library changed.
//
// Parameters:
//   - ctx: bounds the calls.
//   - plays: the plays.
//
// Returns:
//   - []scrobble.Outcome: the outcome of each play up to the first failure.
//   - error: the first failure other than an unknown track.
func (s serverSender) Submit(ctx context.Context, plays []scrobble.Play) ([]scrobble.Outcome, error) {
	outcomes := make([]scrobble.Outcome, 0, len(plays))

	for i := range plays {
		if s.outdated(&plays[i]) {
			outcomes = append(outcomes, scrobble.OutcomeDropped)

			continue
		}

		err := s.server.ReportPlayed(ctx, reported(&plays[i], 0))

		switch {
		case errors.Is(err, source.ErrUnknownTrack):
			outcomes = append(outcomes, scrobble.OutcomeDropped)
		case err != nil:
			return outcomes, err //nolint:wrapcheck // The server names the call.
		default:
			outcomes = append(outcomes, scrobble.OutcomeSent)
		}
	}

	return outcomes, nil
}

// outdated reports whether a play was streamed before the source's library changed, so its track is of another
// server or another user.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - bool: whether the server must not hear of the play.
func (s serverSender) outdated(play *scrobble.Play) bool {
	return play.Revision < s.library
}

// stopped clears the play from playing now on the server. Only a music server hears of a stop, and not of
// a play streamed before the source's library changed.
//
// Parameters:
//   - ctx: bounds the calls.
//   - play: the play.
//   - position: how far the track played.
//
// Returns:
//   - error: the call failure.
func (s serverSender) stopped(ctx context.Context, play *scrobble.Play, position time.Duration) error {
	if s.outdated(play) {
		return nil
	}

	err := s.server.ReportStopped(ctx, reported(play, position))
	if err != nil {
		return fmt.Errorf("stopped: %w", err)
	}

	return nil
}

// reported returns a play as a server hears of it.
//
// Parameters:
//   - play: the play.
//   - position: how far the track played, or 0 for a report that does not say.
//
// Returns:
//   - *source.Play: the play to report.
func reported(play *scrobble.Play, position time.Duration) *source.Play {
	return &source.Play{
		At: play.At, Ref: play.Track.Ref, Title: play.Track.Title, Position: position, Length: play.Track.Length,
		Revision: play.Revision,
	}
}
