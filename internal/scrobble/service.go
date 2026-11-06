// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Service is a scrobbling service the user links to an account of theirs, such as ListenBrainz
// or Last.fm. The dispatcher sends each play to every service that takes it and is linked and
// on.
type Service interface {
	// Name names the service in the scrobble queue, its link and the commands, such as
	// listenbrainz. It never changes.
	Name() string
	// Label names the service as the user reads it, such as ListenBrainz.
	Label() string
	// Setting is the setting that turns the service's submissions on and off.
	Setting() settings.Key[bool]
	// Takes reports whether the service takes a track's plays.
	Takes(track *Track) bool
	// Items names the secrets store items that hold the service's credentials, one per field.
	Items() []string
	// Open returns the sender that reports to the service with its credentials, read from its
	// items in their order.
	Open(creds []secrets.Secret, client *http.Client) (Sender, error)
	// Methods lists the ways to sign in to the service, the usual one first.
	Methods() []signin.Method
	// Begin starts a sign-in with one of the methods. The flow ends in a [signin.Done] whose
	// result names the account and holds the credentials by item, as [Link] stores them.
	Begin(ctx context.Context, method string, in *signin.Inputs, client *http.Client) (signin.Flow, error)
}

// Services lists the scrobbling services gofi links.
type Services []Service

// Sender reports plays to one service.
type Sender interface {
	// Playing reports a play that started as playing now. A failure matching [ErrSignIn] pauses
	// the service until a new login.
	Playing(ctx context.Context, play *Play) error
	// Submit sends queued plays that count. On a failure, the outcomes cover the plays before
	// the one that failed, and the error stands for the rest. A failure matching [ErrRejected]
	// drops them for good. One matching [ErrSignIn] keeps them for a new login.
	Submit(ctx context.Context, plays []Play) ([]Outcome, error)
}

// Play is one play a sender reports.
type Play struct {
	// At is when the play started.
	At time.Time
	// Track is the play's track.
	Track Track
}

// Outcome is what became of one play a sender submitted.
type Outcome int

// Outcomes.
const (
	// OutcomeSent is a play the service recorded.
	OutcomeSent Outcome = iota + 1
	// OutcomeDropped is a play the service refused for good.
	OutcomeDropped
	// OutcomeRetry is a play to send again later.
	OutcomeRetry
)

var (
	// ErrRejected is matched by the failures that sending the same plays again cannot fix.
	ErrRejected = errors.New("the service refused the plays")
	// ErrUnknownService is returned for a service gofi cannot link.
	ErrUnknownService = errors.New("unknown scrobbling service")
	// ErrSignIn is matched by a sender's failures that a new login fixes, such as a revoked
	// token. gofi then sends the service nothing until the user links it again.
	ErrSignIn = errors.New("the service refused the sign-in")
)

// Builtin returns the scrobbling services gofi links: ListenBrainz, then Last.fm.
//
// Parameters:
//   - ends: their API roots.
//
// Returns:
//   - Services: the services.
func Builtin(ends Endpoints) Services {
	return Services{
		listenBrainzService{root: ends.ListenBrainz}, lastfmService{root: ends.Lastfm, poll: lastfmPollEvery},
	}
}

// Named returns the service with a name.
//
// Parameters:
//   - name: the service's name, such as listenbrainz.
//
// Returns:
//   - Service: the service.
//   - error: [ErrUnknownService], naming the services there are, when none has the name.
//
//nolint:ireturn // Each service has its own type.
func (s Services) Named(name string) (Service, error) {
	at := slices.IndexFunc(s, func(service Service) bool { return service.Name() == name })
	if at < 0 {
		return nil, fmt.Errorf("%w %q (use %s)", ErrUnknownService, name, strings.Join(s.Names(), " or "))
	}

	return s[at], nil
}

// Names returns the services' names, in their order.
//
// Returns:
//   - []string: the names.
func (s Services) Names() []string {
	names := make([]string, 0, len(s))
	for _, service := range s {
		names = append(names, service.Name())
	}

	return names
}
