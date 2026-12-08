// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Linker links the scrobbling services while gofi runs and unlinks them, as the gofi scrobble
// commands do. Credentials go only to the secrets store the holder holds.
type Linker struct {
	// db is the open store, which holds the links and the queued plays.
	db *store.Store
	// creds holds the secrets store the credentials go to.
	creds *secrets.Holder
	// client sends the sign-in requests.
	client *http.Client
	// services are the scrobbling services.
	services Services
}

// NewLinker returns a linker that keeps the links in a database and the credentials in the
// secrets store of a holder.
//
// Parameters:
//   - db: the open store.
//   - creds: holds the secrets store.
//   - services: the scrobbling services.
//   - client: sends the sign-in requests.
//
// Returns:
//   - *Linker: the linker.
func NewLinker(db *store.Store, creds *secrets.Holder, services Services, client *http.Client) *Linker {
	return &Linker{db: db, creds: creds, client: client, services: services}
}

// Begin starts a sign-in to a service. The caller shows the flow's steps the user takes part in,
// such as Last.fm's page, and then hands the flow to [Linker.Link].
//
// Parameters:
//   - ctx: bounds the start, such as a call for a request token.
//   - service: the service's name, such as [ListenBrainz].
//   - method: the sign-in method, such as [MethodToken].
//   - in: what the user gave for the method's fields.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [ErrUnknownService], or the service's failure to start.
//
//nolint:ireturn // The flow is the sign-in contract.
func (l *Linker) Begin(ctx context.Context, service, method string, in *signin.Inputs) (signin.Flow, error) {
	linked, err := l.services.Named(service)
	if err != nil {
		return nil, err
	}

	return linked.Begin(ctx, method, in, l.client) //nolint:wrapcheck // Each service names its failure.
}

// Link opens the secrets store, takes the rest of a sign-in's steps, which wait on the service,
// and stores the sign-in through [Link]. It stores a sign-in only when the service took it. The
// store runs under a context that the caller's cancellation does not stop, so a sign-in the
// service took is kept. The flow is closed either way.
//
// Parameters:
//   - ctx: bounds the wait. The dialog cancels it as it closes.
//   - service: the service's name.
//   - flow: the flow [Linker.Begin] started, past the steps the user took part in.
//
// Returns:
//   - string: the account the sign-in linked.
//   - error: [ErrUnknownService], the sign-in's failure, [secrets.ErrNotOpen] or the failure to
//     open the secrets store, or the secrets or database failure.
func (l *Linker) Link(ctx context.Context, service string, flow signin.Flow) (string, error) {
	linked, err := l.services.Named(service)
	if err != nil {
		_ = flow.Close()

		return "", err
	}

	creds, err := l.creds.Open(ctx)
	if err != nil {
		_ = flow.Close()

		return "", err
	}

	result, err := signin.Finish(ctx, flow)
	if err != nil {
		return "", err //nolint:wrapcheck // The flow names its failure.
	}

	keepCtx, done := accounts.Finishing(ctx)
	defer done()

	err = Link(keepCtx, l.db, creds, linked, &result)
	if err != nil {
		return "", err
	}

	return result.User, nil
}

// ScrobbleStatuses reports each scrobbling service through [Statuses], which reads the
// database alone.
//
// Parameters:
//   - ctx: bounds the queries.
//
// Returns:
//   - []Status: each scrobbling service, then the music servers together.
//   - error: the query failure.
func (l *Linker) ScrobbleStatuses(ctx context.Context) ([]Status, error) {
	return Statuses(ctx, l.db, l.services)
}

// UnlinkScrobble removes a service's credentials, its link and the plays queued for it, through
// [Unlink].
//
// Parameters:
//   - ctx: bounds the calls.
//   - service: the service's name, such as [ListenBrainz].
//
// Returns:
//   - error: [secrets.ErrNotOpen] or the failure to open the secrets store,
//     [ErrUnknownService], or the secrets or database failure.
func (l *Linker) UnlinkScrobble(ctx context.Context, service string) error {
	unlinked, err := l.services.Named(service)
	if err != nil {
		return err
	}

	creds, err := l.creds.Open(ctx)
	if err != nil {
		return err
	}

	return Unlink(ctx, l.db, creds, unlinked)
}
