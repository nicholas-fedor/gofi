// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Service is Last.fm as a scrobbling service, which takes the plays of tracks with an artist and a
// title, and never a radio stream's, since a stream title gives no length.
type Service struct {
	// root is the Last.fm API root.
	root string
	// poll is how often a sign-in asks Last.fm whether the user allowed gofi.
	poll time.Duration
}

// sender reports to Last.fm with the user's API account and session key.
type sender struct {
	// client calls Last.fm with the API account.
	client *apiClient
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

// maxScrobbles is the most plays one track.scrobble call takes.
const maxScrobbles = 50

var (
	_ scrobble.Service = Service{root: "", poll: 0}
	_ scrobble.Sender  = sender{client: nil, session: secrets.Secret{}}
)

// NewService returns Last.fm as a scrobbling service on an API root. Its sign-ins ask Last.fm
// every 2 seconds whether the user allowed gofi.
//
// Parameters:
//   - root: the Last.fm API root, such as [DefaultURL].
//
// Returns:
//   - Service: the service.
func NewService(root string) Service {
	return Service{root: root, poll: pollEvery}
}

// Batch returns the most plays one submission takes, which is the 50 scrobbles one track.scrobble
// call takes.
//
// Returns:
//   - int: the most plays.
func (Service) Batch() int {
	return maxScrobbles
}

// Items names the items of the API key, the shared secret, and the session key, in that order.
//
// Returns:
//   - []string: the items.
func (Service) Items() []string {
	return []string{itemLastfmKey, itemLastfmSecret, itemLastfmSession}
}

// Label names Last.fm.
//
// Returns:
//   - string: Last.fm.
func (Service) Label() string {
	return scrobble.LabelOf(scrobble.Lastfm)
}

// Name names Last.fm as the queue does.
//
// Returns:
//   - string: [scrobble.Lastfm].
func (Service) Name() string {
	return scrobble.Lastfm
}

// Open returns the sender of the user's API account and session key.
//
// Parameters:
//   - creds: the API key, the shared secret, and the session key.
//   - client: sends the requests.
//
// Returns:
//   - scrobble.Sender: the sender.
//   - error: the failure to build the client.
//
//nolint:ireturn // Each service has its own sender.
func (s Service) Open(creds []secrets.Secret, client *http.Client) (scrobble.Sender, error) {
	api, err := newAPIClient(s.root, creds[0], creds[1], client)
	if err != nil {
		return nil, fmt.Errorf("last.fm: %w", err)
	}

	return sender{client: api, session: creds[2]}, nil
}

// Setting is scrobble.lastfm.
//
// Returns:
//   - settings.Key[bool]: the setting.
func (Service) Setting() settings.Key[bool] {
	return settings.Lastfm
}

// Takes reports whether a track has an artist and a title and is no radio stream. Last.fm counts a
// track by its length, which a stream title does not give.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether Last.fm takes the track.
func (Service) Takes(track *scrobble.Track) bool {
	return track.Artist != "" && track.Title != "" && !track.Radio
}

// Playing reports a play as playing now.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play.
//
// Returns:
//   - error: the call failure, matching [scrobble.ErrSignIn] for an API account or session Last.fm
//     refuses.
func (s sender) Playing(ctx context.Context, play *scrobble.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.nowPlaying(ctx, s.session, scrobbleOf(play))
	if err != nil {
		return fmt.Errorf("now playing: %w", lastfmFailure(err))
	}

	return nil
}

// Submit scrobbles plays in one batch. Last.fm answers for each play. A play it ignores for its
// artist, its track, or its time is dropped, and one over the daily limit waits.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - plays: the plays, up to 50, which is the most one track.scrobble call takes.
//
// Returns:
//   - []scrobble.Outcome: each play's outcome.
//   - error: the call failure. For a batch Last.fm refuses, it matches [scrobble.ErrRejected],
//     and for an API account or session it refuses, [scrobble.ErrSignIn].
func (s sender) Submit(ctx context.Context, plays []scrobble.Play) ([]scrobble.Outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	batch := make([]trackPlay, 0, len(plays))
	for i := range plays {
		batch = append(batch, *scrobbleOf(&plays[i]))
	}

	codes, err := s.client.scrobble(ctx, s.session, batch)
	if errors.Is(err, errRejected) {
		return nil, fmt.Errorf("%w: %w", scrobble.ErrRejected, err)
	}

	if err != nil {
		return nil, lastfmFailure(err)
	}

	outcomes := make([]scrobble.Outcome, 0, len(codes))

	for _, code := range codes {
		switch code {
		case 0:
			outcomes = append(outcomes, scrobble.OutcomeSent)
		case ignoredArtist, ignoredTrack, ignoredTooOld, ignoredTooNew:
			outcomes = append(outcomes, scrobble.OutcomeDropped)
		default:
			outcomes = append(outcomes, scrobble.OutcomeRetry)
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
//   - *trackPlay: the scrobble.
func scrobbleOf(play *scrobble.Play) *trackPlay {
	return &trackPlay{
		At: play.At, Artist: play.Track.Artist, Title: play.Track.Title, Album: play.Track.Album,
		Length: play.Track.Length,
	}
}

// lastfmFailure returns a Last.fm failure, marked as [scrobble.ErrSignIn] when Last.fm refused the
// API account or the session.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: the failure.
func lastfmFailure(err error) error {
	if errors.Is(err, ErrSignIn) {
		return fmt.Errorf("%w: %w", scrobble.ErrSignIn, err)
	}

	return err
}
