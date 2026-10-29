// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Lastfm is a Last.fm linker that answers from memory, as the Link Last.fm boards' account
// does. It reads nothing of the sign-in it waits for, which the dialog forgets while the wait
// runs. So the race detector watches the dialog alone.
type Lastfm struct {
	// StartErr fails StartLastfm when set.
	StartErr error
	// WaitErr fails WaitLastfm when set.
	WaitErr error
	// Link is what StartLastfm returns, which may be nil.
	Link *scrobble.LastfmLink
	// User is the account WaitLastfm links.
	User string
	// Hold makes WaitLastfm wait until its context ends, as a user who never allows gofi does.
	Hold bool
}

// The Scrobbling boards' account.
const (
	// BoardUser is the account the Scrobbling boards link.
	BoardUser = "nick"
	// BoardToken is a ListenBrainz user token as long as the one the link board masks.
	BoardToken = "0123456789abcdef0123456789abcdef0123"
)

// NewLastfm returns a linker whose sign-ins start with no link and link the boards' account.
//
// Returns:
//   - *Lastfm: the linker.
func NewLastfm() *Lastfm {
	return &Lastfm{StartErr: nil, WaitErr: nil, Link: nil, User: BoardUser, Hold: false}
}

// LastfmAccount returns the API account the Link Last.fm tests type, for a fake Last.fm to answer
// as. It is distinctive so the tests can look for it.
//
// Returns:
//   - lastfmtest.Account: the account.
func LastfmAccount() lastfmtest.Account {
	return lastfmtest.Account{
		Key: "tui-fm-key-SECRET-5555", Secret: "tui-fm-secret-SECRET-6666", User: BoardUser,
		Session: "tui-fm-session-SECRET-7777",
	}
}

// StartLastfm returns Link, or StartErr.
//
// Returns:
//   - *scrobble.LastfmLink: Link.
//   - error: StartErr.
func (f *Lastfm) StartLastfm(context.Context, secrets.Secret, secrets.Secret) (*scrobble.LastfmLink, error) {
	if f.StartErr != nil {
		return nil, f.StartErr
	}

	return f.Link, nil
}

// WaitLastfm returns User, or WaitErr. With Hold set, it waits until ctx ends and returns why.
//
// Parameters:
//   - ctx: ends the wait while Hold is set.
//
// Returns:
//   - string: User.
//   - error: WaitErr, or the context's end.
func (f *Lastfm) WaitLastfm(ctx context.Context, _ *scrobble.LastfmLink) (string, error) {
	if f.Hold {
		<-ctx.Done()

		return "", fmt.Errorf("wait for Last.fm: %w", ctx.Err())
	}

	return f.User, f.WaitErr
}
