// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Token is what a service gives for a sign-in or a renewal. The access token lives in memory
// alone. The secrets store keeps the refresh token.
type Token struct {
	// Expires is when the access token stops working.
	Expires time.Time
	// Access is the access token.
	Access secrets.Secret
	// Refresh is the refresh token, or empty when the answer gave none.
	Refresh secrets.Secret
}

// Refresher trades a refresh token for new tokens, as a service's token endpoint does.
type Refresher interface {
	// Refresh trades refresh for a new access token.
	//
	// Parameters:
	//   - ctx: bounds the call.
	//   - refresh: the refresh token.
	//
	// Returns:
	//   - Token: the new tokens, with the refresh token that replaced refresh, or none.
	//   - error: the call failure, such as a refresh token the service no longer accepts.
	Refresh(ctx context.Context, refresh secrets.Secret) (Token, error)
}
