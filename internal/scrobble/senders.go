// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// outcome is what became of one queued play after a submission.
type outcome int

// sender reports plays to one service.
type sender interface {
	// playing reports a play that started.
	playing(ctx context.Context, ev *event) error
	// stopped reports a play that ended.
	stopped(ctx context.Context, ev *event) error
	// submit sends queued plays that count. On a failure, the outcomes cover the plays before
	// the one that failed, and the error stands for the rest.
	submit(ctx context.Context, plays []row) ([]outcome, error)
}

// listenBrainzSender reports to ListenBrainz with the user's token.
type listenBrainzSender struct {
	// client calls ListenBrainz.
	client *listenbrainz.Client
	// token is the user's token.
	token secrets.Secret
}

// lastfmSender reports to Last.fm with the user's API account and session key.
type lastfmSender struct {
	// client calls Last.fm with the API account.
	client *lastfm.Client
	// session is the session key.
	session secrets.Secret
}

// serverSender reports to the music server the plays of its own tracks.
type serverSender struct {
	// server is the server.
	server source.Reporter
}

// Outcomes.
const (
	// outcomeSent is a play the service recorded.
	outcomeSent outcome = iota + 1
	// outcomeDropped is a play the service refused for good.
	outcomeDropped
	// outcomeRetry is a play to send again later.
	outcomeRetry
)

// errRejected is matched by the failures that sending the same plays again cannot fix.
var errRejected = errors.New("the service refused the plays")

var (
	_ sender = listenBrainzSender{client: nil, token: secrets.Secret{}}
	_ sender = lastfmSender{client: nil, session: secrets.Secret{}}
	_ sender = serverSender{server: nil}
)

// playing reports a play as playing now.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - ev: the play's start.
//
// Returns:
//   - error: the call failure.
func (s listenBrainzSender) playing(ctx context.Context, ev *event) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.PlayingNow(ctx, s.token, &listenbrainz.Listen{
		At: ev.at, Artist: ev.track.Artist, Title: ev.track.Title, Album: ev.track.Album, Length: ev.track.Length,
	})
	if err != nil {
		return fmt.Errorf("now playing: %w", err)
	}

	return nil
}

// stopped sends nothing, because ListenBrainz forgets playing now on its own.
//
// Returns:
//   - error: always nil.
func (listenBrainzSender) stopped(context.Context, *event) error {
	return nil
}

// submit sends plays as one submission, which ListenBrainz takes or refuses whole.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - plays: the plays.
//
// Returns:
//   - []outcome: every play sent.
//   - error: the call failure. For listens ListenBrainz refuses, it is a refusal that sending
//     them again cannot fix.
func (s listenBrainzSender) submit(ctx context.Context, plays []row) ([]outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	listens := make([]listenbrainz.Listen, 0, len(plays))
	for i := range plays {
		listens = append(listens, listenbrainz.Listen{
			At: plays[i].at, Artist: plays[i].track.Artist, Title: plays[i].track.Title, Album: plays[i].track.Album,
			Length: plays[i].track.Length,
		})
	}

	err := s.client.Submit(ctx, s.token, listens)
	if errors.Is(err, listenbrainz.ErrRejected) {
		return nil, fmt.Errorf("%w: %w", errRejected, err)
	}

	if err != nil {
		return nil, err //nolint:wrapcheck // The client names the call.
	}

	return slices.Repeat([]outcome{outcomeSent}, len(plays)), nil
}

// playing reports a play as playing now.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - ev: the play's start.
//
// Returns:
//   - error: the call failure.
func (s lastfmSender) playing(ctx context.Context, ev *event) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.NowPlaying(ctx, s.session, &lastfm.Scrobble{
		At: ev.at, Artist: ev.track.Artist, Title: ev.track.Title, Album: ev.track.Album, Length: ev.track.Length,
	})
	if err != nil {
		return fmt.Errorf("now playing: %w", err)
	}

	return nil
}

// stopped sends nothing, because Last.fm forgets playing now on its own.
//
// Returns:
//   - error: always nil.
func (lastfmSender) stopped(context.Context, *event) error {
	return nil
}

// submit scrobbles plays in one batch. Last.fm answers for each play: a play it ignores for
// its artist, its track or its time is dropped, and one over the daily limit waits.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - plays: the plays, up to [lastfm.MaxBatch].
//
// Returns:
//   - []outcome: each play's outcome.
//   - error: the call failure. For a batch Last.fm refuses, it is a refusal that sending it
//     again cannot fix.
func (s lastfmSender) submit(ctx context.Context, plays []row) ([]outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	batch := make([]lastfm.Scrobble, 0, len(plays))
	for i := range plays {
		batch = append(batch, lastfm.Scrobble{
			At: plays[i].at, Artist: plays[i].track.Artist, Title: plays[i].track.Title, Album: plays[i].track.Album,
			Length: plays[i].track.Length,
		})
	}

	codes, err := s.client.Scrobble(ctx, s.session, batch)
	if errors.Is(err, lastfm.ErrRejected) {
		return nil, fmt.Errorf("%w: %w", errRejected, err)
	}

	if err != nil {
		return nil, err //nolint:wrapcheck // The client names the call.
	}

	outcomes := make([]outcome, 0, len(codes))

	for _, code := range codes {
		switch code {
		case 0:
			outcomes = append(outcomes, outcomeSent)
		case lastfm.IgnoredArtist, lastfm.IgnoredTrack, lastfm.IgnoredTooOld, lastfm.IgnoredTooNew:
			outcomes = append(outcomes, outcomeDropped)
		default:
			outcomes = append(outcomes, outcomeRetry)
		}
	}

	return outcomes, nil
}

// playing shows the play as playing now on the server.
//
// Parameters:
//   - ctx: bounds the calls.
//   - ev: the play's start.
//
// Returns:
//   - error: the call failure.
func (s serverSender) playing(ctx context.Context, ev *event) error {
	err := s.server.ReportPlaying(ctx, &source.Play{
		At: ev.at, Ref: ev.track.Ref, Title: ev.track.Title, Position: 0, Length: ev.track.Length,
	})
	if err != nil {
		return fmt.Errorf("now playing: %w", err)
	}

	return nil
}

// stopped clears the play from playing now on the server.
//
// Parameters:
//   - ctx: bounds the calls.
//   - ev: the play's end.
//
// Returns:
//   - error: the call failure.
func (s serverSender) stopped(ctx context.Context, ev *event) error {
	err := s.server.ReportStopped(ctx, &source.Play{
		At: ev.at, Ref: ev.track.Ref, Title: ev.track.Title, Position: ev.position, Length: ev.track.Length,
	})
	if err != nil {
		return fmt.Errorf("stopped: %w", err)
	}

	return nil
}

// submit adds each play to the server's play counts, one call each. A track the server does
// not have is dropped.
//
// Parameters:
//   - ctx: bounds the calls.
//   - plays: the plays.
//
// Returns:
//   - []outcome: the outcome of each play up to the first failure.
//   - error: the first failure other than an unknown track.
func (s serverSender) submit(ctx context.Context, plays []row) ([]outcome, error) {
	outcomes := make([]outcome, 0, len(plays))

	for i := range plays {
		err := s.server.ReportPlayed(ctx, &source.Play{
			At: plays[i].at, Ref: plays[i].track.Ref, Title: plays[i].track.Title, Position: 0,
			Length: plays[i].track.Length,
		})

		switch {
		case errors.Is(err, source.ErrUnknownTrack):
			outcomes = append(outcomes, outcomeDropped)
		case err != nil:
			return outcomes, err //nolint:wrapcheck // The server names the call.
		default:
			outcomes = append(outcomes, outcomeSent)
		}
	}

	return outcomes, nil
}
