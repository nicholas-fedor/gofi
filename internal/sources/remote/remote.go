// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Registrar receives playback sources by key.
type Registrar interface {
	Register(name string, src sources.Source)
}

// Server is a library server gofi syncs and plays from, whatever its kind.
type Server interface {
	// Describe checks the server and returns the software it runs, such as navidrome, or "".
	Describe(ctx context.Context) (string, error)
	// Scan reports the state of the server's library scan, empty when the server cannot say.
	Scan(ctx context.Context) (ScanState, error)
	// Page returns up to size songs from offset on, as tracks with Ref set.
	Page(ctx context.Context, offset, size int) ([]library.Track, error)
	// Paging returns how a sync pages through the server's songs.
	Paging() Paging
	// Source returns the playback source for the server's songs.
	Source() sources.Source
}

// Paging is how a sync pages through a server's songs.
type Paging struct {
	// Size is how many songs one request asks for.
	Size int
	// Workers is how many page requests are in flight at once.
	Workers int
}

// ScanState is the state of a server's library scan.
type ScanState struct {
	// LastScan is when the last scan finished, or "" when the server cannot say.
	LastScan string
	// Scanning reports whether a scan is running.
	Scanning bool
}

// Source kinds.
const (
	// KindSubsonic names Subsonic-compatible sources, such as Navidrome.
	KindSubsonic = "subsonic"
	// KindJellyfin names Jellyfin servers.
	KindJellyfin = "jellyfin"
)

// ErrUnknownKind is returned for a source kind gofi cannot connect to.
var ErrUnknownKind = errors.New("unknown source kind")

// Kinds returns every source kind gofi can connect to.
//
// Returns:
//   - []string: the kinds.
func Kinds() []string {
	return []string{KindSubsonic, KindJellyfin, KindPlex}
}

// Key names an account's songs in queue items and the interface, such as "navidrome:3".
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the key.
func Key(acct *accounts.Account) string {
	label := acct.Server
	if label == "" {
		label = acct.Kind
	}

	return library.SourceKey(label, acct.ID)
}

// Connect builds the server of an account from its stored credentials.
//
// Parameters:
//   - ctx: bounds reading the credentials.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - Server: the server.
//   - error: [ErrUnknownKind], or the credentials failure.
//
//nolint:ireturn // Each kind has its own server type.
func Connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) (Server, error) {
	if !slices.Contains(Kinds(), acct.Kind) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	fields, err := accounts.Credentials(ctx, creds, acct)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	var server Server

	switch acct.Kind {
	case KindSubsonic:
		server, err = newSubsonicServer(acct, fields, client)
	case KindJellyfin:
		server, err = newJellyfinServer(acct, fields, client)
	case KindPlex:
		server, err = newPlexServer(acct, fields, creds, client)
	default:
		err = fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	if err != nil {
		return nil, err
	}

	return server, nil
}

// Register adds the playback source of every account to registrar. An account that cannot be
// connected is skipped and reported, and the others still register.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - db: the database.
//   - creds: the secrets store.
//   - registrar: receives the sources.
//   - client: the HTTP client.
//
// Returns:
//   - error: the failures, joined, or nil.
func Register(
	ctx context.Context, db *store.Store, creds secrets.Store, registrar Registrar, client *http.Client,
) error {
	all, err := accounts.List(ctx, db)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	var errs []error

	for i := range all {
		server, connectErr := Connect(ctx, creds, &all[i], client)
		if connectErr != nil {
			errs = append(errs, fmt.Errorf("connect %s: %w", all[i].Name, connectErr))

			continue
		}

		registrar.Register(Key(&all[i]), server.Source())
	}

	return errors.Join(errs...)
}
