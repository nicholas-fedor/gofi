// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestMethodOf covers reading an account's method from the credential fields it keeps: the API
// key, a password's salt and token, and none recorded.
func TestMethodOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		fields []string
		want   string
	}{
		{"api key", []string{signin.FieldAPIKey}, signin.MethodAPIKey},
		{"salt and token", []string{"salt", "token"}, signin.MethodPassword},
		{"none", nil, signin.MethodPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			acct := accounts.Account{Kind: accounts.KindSubsonic, Fields: tt.fields}
			assert.Equal(t, tt.want, MethodOf(&acct))
		})
	}
}
