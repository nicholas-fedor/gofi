// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cause

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStatus covers each error status's kind and the message, as in HTTP 503.
func TestStatus(t *testing.T) {
	t.Parallel()

	// tests lists each status and the kind it reads as.
	tests := []struct {
		code int
		want Kind
	}{
		{code: 400, want: Unknown},
		{code: 401, want: SignIn},
		{code: 403, want: Forbidden},
		{code: 404, want: NotFound},
		{code: 410, want: NotFound},
		{code: 429, want: RateLimited},
		{code: 500, want: ServerError},
		{code: 503, want: ServerError},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, Of(Status(tt.code)), "HTTP %d", tt.code)
	}

	require.EqualError(t, Status(503), "HTTP 503")
}
