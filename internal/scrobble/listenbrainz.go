// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// listenBrainzService is ListenBrainz, which takes any play with an artist and a title.
type listenBrainzService struct {
	// root is the ListenBrainz API root.
	root string
}

// listenBrainzSender reports to ListenBrainz with the user's token.
type listenBrainzSender struct {
	// client calls ListenBrainz.
	client *listenbrainz.Client
	// token is the user's token.
	token secrets.Secret
}

// itemListenBrainzToken is the secrets store item of the ListenBrainz user token.
const itemListenBrainzToken = "scrobble/listenbrainz/token"

var (
	_ Service = listenBrainzService{root: ""}
	_ Sender  = listenBrainzSender{client: nil, token: secrets.Secret{}}
)

// Items names the item of the user token.
//
// Returns:
//   - []string: the item.
func (listenBrainzService) Items() []string {
	return []string{itemListenBrainzToken}
}

// Label names ListenBrainz.
//
// Returns:
//   - string: ListenBrainz.
func (listenBrainzService) Label() string {
	return "ListenBrainz"
}

// Name names ListenBrainz as the queue does.
//
// Returns:
//   - string: [ListenBrainz].
func (listenBrainzService) Name() string {
	return ListenBrainz
}

// Open returns the sender of the user token.
//
// Parameters:
//   - creds: the user token.
//   - client: sends the requests.
//
// Returns:
//   - Sender: the sender.
//   - error: the failure to build the client.
//
//nolint:ireturn // Each service has its own sender.
func (s listenBrainzService) Open(creds []secrets.Secret, client *http.Client) (Sender, error) {
	api, err := listenbrainz.New(s.root, client)
	if err != nil {
		return nil, fmt.Errorf("listenbrainz: %w", err)
	}

	return listenBrainzSender{client: api, token: creds[0]}, nil
}

// Setting is scrobble.listenbrainz.
//
// Returns:
//   - settings.Key[bool]: the setting.
func (listenBrainzService) Setting() settings.Key[bool] {
	return settings.ListenBrainz
}

// Takes reports whether a track has an artist and a title, which is all ListenBrainz asks of a
// play, a radio stream's title among them.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether ListenBrainz takes the track.
func (listenBrainzService) Takes(track *Track) bool {
	return track.Artist != "" && track.Title != ""
}

// Playing reports a play as playing now.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play.
//
// Returns:
//   - error: the call failure, matching [ErrSignIn] for a token ListenBrainz refuses.
func (s listenBrainzSender) Playing(ctx context.Context, play *Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.PlayingNow(ctx, s.token, listenOf(play))
	if err != nil {
		return fmt.Errorf("now playing: %w", listenBrainzFailure(err))
	}

	return nil
}

// Submit sends plays as one submission, which ListenBrainz takes or refuses whole.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - plays: the plays.
//
// Returns:
//   - []Outcome: every play sent.
//   - error: the call failure. For listens ListenBrainz refuses, it matches [ErrRejected], and
//     for a token it refuses, [ErrSignIn].
func (s listenBrainzSender) Submit(ctx context.Context, plays []Play) ([]Outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	listens := make([]listenbrainz.Listen, 0, len(plays))
	for i := range plays {
		listens = append(listens, *listenOf(&plays[i]))
	}

	err := s.client.Submit(ctx, s.token, listens)
	if errors.Is(err, listenbrainz.ErrRejected) {
		return nil, fmt.Errorf("%w: %w", ErrRejected, err)
	}

	if err != nil {
		return nil, listenBrainzFailure(err)
	}

	return slices.Repeat([]Outcome{OutcomeSent}, len(plays)), nil
}

// listenOf returns a play as ListenBrainz takes it.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - *listenbrainz.Listen: the listen.
func listenOf(play *Play) *listenbrainz.Listen {
	return &listenbrainz.Listen{
		At: play.At, Artist: play.Track.Artist, Title: play.Track.Title, Album: play.Track.Album,
		Length: play.Track.Length,
	}
}

// listenBrainzFailure returns a ListenBrainz failure, marked as [ErrSignIn] when ListenBrainz
// refused the token.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: the failure.
func listenBrainzFailure(err error) error {
	if errors.Is(err, listenbrainz.ErrBadToken) {
		return fmt.Errorf("%w: %w", ErrSignIn, err)
	}

	return err
}
