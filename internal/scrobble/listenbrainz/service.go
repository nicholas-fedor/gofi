// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Service is ListenBrainz as a scrobbling service, which takes any play with an artist and a title.
type Service struct {
	// root is the ListenBrainz API root.
	root string
}

// sender reports to ListenBrainz with the user's token.
type sender struct {
	// client calls ListenBrainz.
	client *apiClient
	// token is the user's token.
	token secrets.Secret
}

// itemListenBrainzToken is the secrets store item of the ListenBrainz user token.
const itemListenBrainzToken = "scrobble/listenbrainz/token"

// maxListens is the most listens one submit-listens request takes.
const maxListens = 1000

var (
	_ scrobble.Service = Service{root: ""}
	_ scrobble.Sender  = sender{client: nil, token: secrets.Secret{}}
)

// NewService returns ListenBrainz as a scrobbling service on an API root.
//
// Parameters:
//   - root: the ListenBrainz API root, such as [DefaultURL].
//
// Returns:
//   - Service: the service.
func NewService(root string) Service {
	return Service{root: root}
}

// Batch returns the most plays one submission takes, which is the 1,000 listens one submit-listens
// request takes.
//
// Returns:
//   - int: the most plays.
func (Service) Batch() int {
	return maxListens
}

// Begin checks the user token with ListenBrainz when the flow's one step is taken.
//
// Parameters:
//   - method: [scrobble.MethodToken].
//   - in: the user token.
//   - client: sends the requests.
//
// Returns:
//   - signin.Flow: the flow. Its step is [signin.Done] with the token's account and the token. Its
//     failure matches [ErrBadToken] for a token ListenBrainz refuses.
//   - error: [signin.ErrUnknownMethod], or the failure to build the client.
//
//nolint:ireturn // The flow is the sign-in contract.
func (s Service) Begin(
	_ context.Context, method string, in *signin.Inputs, client *http.Client,
) (signin.Flow, error) {
	if method != scrobble.MethodToken {
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}

	api, err := newAPIClient(s.root, client)
	if err != nil {
		return nil, fmt.Errorf("listenbrainz: %w", err)
	}

	token := in.Secrets[scrobble.FieldToken]

	return signin.Once(func(ctx context.Context) (signin.Result, error) {
		user, validateErr := api.validate(ctx, token)
		if validateErr != nil {
			return signin.Result{}, fmt.Errorf("log in to ListenBrainz: %w", validateErr)
		}

		return signin.Result{
			Secrets: map[string]secrets.Secret{itemListenBrainzToken: token},
			Extra:   nil, Name: "", URL: "", User: user, Software: "", Summary: "", Albums: 0,
		}, nil
	}), nil
}

// Items names the item of the user token.
//
// Returns:
//   - []string: the item.
func (Service) Items() []string {
	return []string{itemListenBrainzToken}
}

// Label names ListenBrainz.
//
// Returns:
//   - string: ListenBrainz.
func (Service) Label() string {
	return scrobble.LabelOf(scrobble.ListenBrainz)
}

// Methods lists the one way to sign in, the user token.
//
// Returns:
//   - []signin.Method: the method.
func (Service) Methods() []signin.Method {
	return []signin.Method{{
		Name: scrobble.MethodToken, Label: "user token", Page: "", Redirect: "", Fields: []signin.Field{{
			Name: scrobble.FieldToken, Label: "user token", Secret: true, Optional: false, EditRequired: false,
			Kept: false,
		}},
	}}
}

// Name names ListenBrainz as the queue does.
//
// Returns:
//   - string: [scrobble.ListenBrainz].
func (Service) Name() string {
	return scrobble.ListenBrainz
}

// Open returns the sender of the user token.
//
// Parameters:
//   - creds: the user token.
//   - client: sends the requests.
//
// Returns:
//   - scrobble.Sender: the sender.
//   - error: the failure to build the client.
//
//nolint:ireturn // Each service has its own sender.
func (s Service) Open(creds []secrets.Secret, client *http.Client) (scrobble.Sender, error) {
	api, err := newAPIClient(s.root, client)
	if err != nil {
		return nil, fmt.Errorf("listenbrainz: %w", err)
	}

	return sender{client: api, token: creds[0]}, nil
}

// Setting is scrobble.listenbrainz.
//
// Returns:
//   - settings.Key[bool]: the setting.
func (Service) Setting() settings.Key[bool] {
	return settings.ListenBrainz
}

// Takes reports whether a track has an artist and a title, which is all ListenBrainz needs of a
// play, as a radio stream's title does too.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether ListenBrainz takes the track.
func (Service) Takes(track *scrobble.Track) bool {
	return track.Artist != "" && track.Title != ""
}

// Playing reports a play as playing now.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play.
//
// Returns:
//   - error: the call failure, matching [scrobble.ErrSignIn] for a token ListenBrainz refuses.
func (s sender) Playing(ctx context.Context, play *scrobble.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.playingNow(ctx, s.token, listenOf(play))
	if err != nil {
		return fmt.Errorf("now playing: %w", listenBrainzFailure(err))
	}

	return nil
}

// Submit sends plays as one submission, which ListenBrainz takes or refuses whole.
//
// A play whose listen breaks the bounds ListenBrainz documents for one listen is dropped alone and
// never sent, so it cannot get the whole submission refused.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - plays: the plays.
//
// Returns:
//   - []scrobble.Outcome: each play's outcome, sent or dropped.
//   - error: the call failure. For listens ListenBrainz refuses, it matches
//     [scrobble.ErrRejected], and for a token it refuses, [scrobble.ErrSignIn].
func (s sender) Submit(ctx context.Context, plays []scrobble.Play) ([]scrobble.Outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	outcomes := make([]scrobble.Outcome, 0, len(plays))
	listens := make([]trackPlay, 0, len(plays))

	for i := range plays {
		one := listenOf(&plays[i])
		if !withinBounds(one) {
			outcomes = append(outcomes, scrobble.OutcomeDropped)

			continue
		}

		outcomes = append(outcomes, scrobble.OutcomeSent)
		listens = append(listens, *one)
	}

	if len(listens) == 0 {
		return outcomes, nil
	}

	err := s.client.submit(ctx, s.token, listens)
	if errors.Is(err, errRejected) {
		return nil, fmt.Errorf("%w: %w", scrobble.ErrRejected, err)
	}

	if err != nil {
		return nil, listenBrainzFailure(err)
	}

	return outcomes, nil
}

// listenOf returns a play as ListenBrainz takes it.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - *trackPlay: the listen.
func listenOf(play *scrobble.Play) *trackPlay {
	return &trackPlay{
		At: play.At, Artist: play.Track.Artist, Title: play.Track.Title, Album: play.Track.Album,
		Length: play.Track.Length,
	}
}

// listenBrainzFailure returns a ListenBrainz failure, marked as [scrobble.ErrSignIn] when
// ListenBrainz refused the token.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: the failure.
func listenBrainzFailure(err error) error {
	if errors.Is(err, ErrBadToken) {
		return fmt.Errorf("%w: %w", scrobble.ErrSignIn, err)
	}

	return err
}
