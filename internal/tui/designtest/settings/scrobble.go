// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Lastfm is a Last.fm linker that answers from memory, as the Link Last.fm boards' account
// does. Its sign-ins contain only their page, which the dialog forgets while the wait runs. That
// leaves the dialog alone for the race detector to watch.
type Lastfm struct {
	// StartErr fails Begin when set.
	StartErr error
	// WaitErr fails Link when set.
	WaitErr error
	// Page is the page each sign-in shows first.
	Page string
	// User is the account Link links.
	User string
	// Hold makes Link wait until its context ends, as a user who never allows gofi does.
	Hold bool
}

// Scrobbler links the scrobbling services as the Settings view's linker.
//
// It reports and unlinks the links of its [ScrobbleLinks], and signs in to Last.fm as its [Lastfm]
// does.
type Scrobbler struct {
	*ScrobbleLinks
	*Lastfm
}

// pageFlow is a sign-in whose one step shows a page, as a Last.fm sign-in's first step does.
type pageFlow struct {
	// page is the page.
	page string
}

// The Scrobbling boards' account.
const (
	// BoardUser is the account the Scrobbling boards link.
	BoardUser = "nick"
	// BoardToken is a ListenBrainz user token as long as the one the link board masks.
	BoardToken = "0123456789abcdef0123456789abcdef0123"
	// BoardPage is the page where the boards' account allows gofi on Last.fm.
	BoardPage = "https://www.last.fm/api/auth/?api_key=board&token=board"
)

var _ signin.Flow = (*pageFlow)(nil)

// NewLastfm returns a linker whose sign-ins show the boards' page and link the boards' account.
//
// Returns:
//   - *Lastfm: the linker.
func NewLastfm() *Lastfm {
	return &Lastfm{StartErr: nil, WaitErr: nil, Page: BoardPage, User: BoardUser, Hold: false}
}

// NewScrobbler returns a linker that reports links and signs in to Last.fm as the boards' account.
//
// Parameters:
//   - links: how the services are linked.
//
// Returns:
//   - *Scrobbler: the linker.
func NewScrobbler(links []scrobble.Status) *Scrobbler {
	return &Scrobbler{
		ScrobbleLinks: &ScrobbleLinks{Err: nil, UnlinkErr: nil, Statuses: links, Unlinked: nil}, Lastfm: NewLastfm(),
	}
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

// Begin starts a sign-in that shows Page.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: StartErr.
//
//nolint:ireturn // The flow is the sign-in contract.
func (f *Lastfm) Begin(context.Context, string, string, *signin.Inputs) (signin.Flow, error) {
	if f.StartErr != nil {
		return nil, f.StartErr
	}

	return &pageFlow{page: f.Page}, nil
}

// Link links User, or waits until ctx ends when Hold is set.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - string: User.
//   - error: WaitErr, or the end of ctx while held.
func (f *Lastfm) Link(ctx context.Context, _ string, _ signin.Flow) (string, error) {
	if f.Hold {
		<-ctx.Done()

		return "", fmt.Errorf("wait for Last.fm: %w", ctx.Err())
	}

	return f.User, f.WaitErr
}

// Close drops nothing, since the flow has only its page.
//
// Returns:
//   - error: always nil.
func (*pageFlow) Close() error {
	return nil
}

// Next shows the page.
//
// Returns:
//   - signin.Step: the page.
//   - error: always nil.
//
//nolint:ireturn // Each step has its own type.
func (p *pageFlow) Next(context.Context) (signin.Step, error) {
	return signin.Prompt{Listening: nil, Paste: nil, Code: "", URL: p.page, Redirect: "", Expires: 0}, nil
}
