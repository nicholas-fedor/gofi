// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// lastfmService is Last.fm, which takes the plays of tracks with an artist and a title, and
// never a radio stream's, since a stream title gives no length.
type lastfmService struct {
	// root is the Last.fm API root.
	root string
	// poll is how often a sign-in asks Last.fm whether the user allowed gofi.
	poll time.Duration
}

// lastfmSender reports to Last.fm with the user's API account and session key.
type lastfmSender struct {
	// client calls Last.fm with the API account.
	client *lastfm.Client
	// session is the session key.
	session secrets.Secret
}

// The secrets store items of Last.fm, one per credential field.
const (
	// itemLastfmKey is the user's Last.fm API key.
	itemLastfmKey = "scrobble/lastfm/api-key"
	// itemLastfmSecret is the user's Last.fm shared secret.
	itemLastfmSecret = "scrobble/lastfm/secret"
	// itemLastfmSession is the Last.fm session key of the user's sign-in.
	itemLastfmSession = "scrobble/lastfm/session"
)

var (
	_ Service = lastfmService{root: "", poll: 0}
	_ Sender  = lastfmSender{client: nil, session: secrets.Secret{}}
)

// Items names the items of the API key, the shared secret and the session key, in that order.
//
// Returns:
//   - []string: the items.
func (lastfmService) Items() []string {
	return []string{itemLastfmKey, itemLastfmSecret, itemLastfmSession}
}

// Label names Last.fm.
//
// Returns:
//   - string: Last.fm.
func (lastfmService) Label() string {
	return lastfmLabel
}

// Name names Last.fm as the queue does.
//
// Returns:
//   - string: [Lastfm].
func (lastfmService) Name() string {
	return Lastfm
}

// Open returns the sender of the user's API account and session key.
//
// Parameters:
//   - creds: the API key, the shared secret and the session key.
//   - client: sends the requests.
//
// Returns:
//   - Sender: the sender.
//   - error: the failure to build the client.
//
//nolint:ireturn // Each service has its own sender.
func (s lastfmService) Open(creds []secrets.Secret, client *http.Client) (Sender, error) {
	api, err := lastfm.New(s.root, creds[0], creds[1], client)
	if err != nil {
		return nil, fmt.Errorf("last.fm: %w", err)
	}

	return lastfmSender{client: api, session: creds[2]}, nil
}

// Setting is scrobble.lastfm.
//
// Returns:
//   - settings.Key[bool]: the setting.
func (lastfmService) Setting() settings.Key[bool] {
	return settings.Lastfm
}

// Takes reports whether a track has an artist and a title and is no radio stream. Last.fm counts
// a track by its length, which a stream title does not give.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether Last.fm takes the track.
func (lastfmService) Takes(track *Track) bool {
	return track.Artist != "" && track.Title != "" && !track.Radio
}

// Playing reports a play as playing now.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play.
//
// Returns:
//   - error: the call failure, matching [ErrSignIn] for an API account or session Last.fm
//     refuses.
func (s lastfmSender) Playing(ctx context.Context, play *Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.NowPlaying(ctx, s.session, scrobbleOf(play))
	if err != nil {
		return fmt.Errorf("now playing: %w", lastfmFailure(err))
	}

	return nil
}

// Submit scrobbles plays in one batch. Last.fm answers for each play: a play it ignores for its
// artist, its track or its time is dropped, and one over the daily limit waits.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - plays: the plays, up to [lastfm.MaxBatch].
//
// Returns:
//   - []Outcome: each play's outcome.
//   - error: the call failure. For a batch Last.fm refuses, it matches [ErrRejected], and for
//     an API account or session it refuses, [ErrSignIn].
func (s lastfmSender) Submit(ctx context.Context, plays []Play) ([]Outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	batch := make([]lastfm.Scrobble, 0, len(plays))
	for i := range plays {
		batch = append(batch, *scrobbleOf(&plays[i]))
	}

	codes, err := s.client.Scrobble(ctx, s.session, batch)
	if errors.Is(err, lastfm.ErrRejected) {
		return nil, fmt.Errorf("%w: %w", ErrRejected, err)
	}

	if err != nil {
		return nil, lastfmFailure(err)
	}

	outcomes := make([]Outcome, 0, len(codes))

	for _, code := range codes {
		switch code {
		case 0:
			outcomes = append(outcomes, OutcomeSent)
		case lastfm.IgnoredArtist, lastfm.IgnoredTrack, lastfm.IgnoredTooOld, lastfm.IgnoredTooNew:
			outcomes = append(outcomes, OutcomeDropped)
		default:
			outcomes = append(outcomes, OutcomeRetry)
		}
	}

	return outcomes, nil
}

// scrobbleOf returns a play as Last.fm takes it.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - *lastfm.Scrobble: the scrobble.
func scrobbleOf(play *Play) *lastfm.Scrobble {
	return &lastfm.Scrobble{
		At: play.At, Artist: play.Track.Artist, Title: play.Track.Title, Album: play.Track.Album,
		Length: play.Track.Length,
	}
}

// lastfmFailure returns a Last.fm failure, marked as [ErrSignIn] when Last.fm refused the API
// account or the session.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: the failure.
func lastfmFailure(err error) error {
	if errors.Is(err, lastfm.ErrSignIn) {
		return fmt.Errorf("%w: %w", ErrSignIn, err)
	}

	return err
}
