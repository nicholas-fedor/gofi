// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"golang.org/x/oauth2"
)

// TestNewToken covers the tokens of a token endpoint's answer. The access token lasts the
// seconds the answer gives. An answer that gives none, a negative count or one too long for a
// Duration, such as 2^63 - 1 seconds, gets an hour, rather than a lifetime that wraps into the
// past. An answer without a refresh token has an empty one.
func TestNewToken(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		refresh   string
		expiresIn int
		life      time.Duration
	}{
		{name: "ten minutes", refresh: "r-1", expiresIn: 600, life: 10 * time.Minute},
		{name: "none given", refresh: "r-1", expiresIn: 0, life: time.Hour},
		{name: "negative", refresh: "", expiresIn: -5, life: time.Hour},
		{name: "too long for a Duration", refresh: "", expiresIn: math.MaxInt, life: time.Hour},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			token := NewToken("a-1", tt.refresh, tt.expiresIn)
			assert.Equal(t, "a-1", token.Access.Reveal())
			assert.Equal(t, tt.refresh, token.Refresh.Reveal())
			assert.Equal(t, tt.refresh == "", token.Refresh.Empty())
			assert.WithinDuration(t, time.Now().Add(tt.life), token.Expires, time.Minute)
		})
	}
}

// TestSeconds covers the seconds of an OAuth answer: a positive count is its time, and a count
// left out, negative or too long for a Duration gives the fallback.
func TestSeconds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		count int
		want  time.Duration
	}{
		{name: "five seconds", count: 5, want: 5 * time.Second},
		{name: "left out", count: 0, want: time.Minute},
		{name: "negative", count: -1, want: time.Minute},
		{name: "the largest int", count: math.MaxInt, want: time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Seconds(tt.count, time.Minute))
		})
	}
}

// TestTokenOf covers the tokens of an answer as golang.org/x/oauth2 reads it. The access token
// lasts the seconds of the answer's expires_in. An answer that gives none, or a count too long
// for a Duration, gets an hour, rather than the 68 years x/oauth2 caps such a count at.
func TestTokenOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		extra map[string]any
		name  string
		life  time.Duration
	}{
		{name: "ten minutes", extra: map[string]any{"expires_in": float64(600)}, life: 10 * time.Minute},
		{name: "none given", extra: map[string]any{}, life: time.Hour},
		{name: "too long for a Duration", extra: map[string]any{"expires_in": float64(math.MaxInt)}, life: time.Hour},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			answer := (&oauth2.Token{
				AccessToken: "a-1", TokenType: "Bearer", RefreshToken: "r-1",
				Expiry: time.Now().Add(68 * 365 * 24 * time.Hour), ExpiresIn: 0,
			}).WithExtra(tt.extra)

			token := TokenOf(answer)
			assert.Equal(t, "a-1", token.Access.Reveal())
			assert.Equal(t, "r-1", token.Refresh.Reveal())
			assert.WithinDuration(t, time.Now().Add(tt.life), token.Expires, time.Minute)
		})
	}
}
