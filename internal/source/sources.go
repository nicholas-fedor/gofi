// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Source opens items by reference.
type Source interface {
	// Open returns the stream for ref. The caller closes it.
	Open(ctx context.Context, ref string) (*media.Stream, error)
}

// ErrUnknownSource is returned for an item of a source that does not play, such as one that is
// not registered or could not be built.
var ErrUnknownSource = errors.New("unknown source")

// ErrSignIn is matched by every failure that signing in to a source again fixes, such as
// credentials missing from the secrets store, credentials the service refuses, or a sign-in the
// service revoked. Sources wrap such failures with it, so callers tell them apart with
// [errors.Is] whatever the source's kind.
var ErrSignIn = errors.New("sign in again")

// ErrNotAllowed is matched by a refusal of one operation to the account, such as a stream or a
// scrobble its user has no permission for. The service answered, and signing in again does not
// change what the account may do.
var ErrNotAllowed = errors.New("the server does not allow this account to do that")
