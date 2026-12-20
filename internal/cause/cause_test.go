// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cause

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOf covers what each kind of failure reads as, wrapped as the callers wrap it. A mark comes
// before the chain below it.
func TestOf(t *testing.T) {
	t.Parallel()

	sentinel := New("the service refused the token", SignIn)
	dial := func(errno error) error {
		return fmt.Errorf("get: %w", &net.OpError{Op: "dial", Net: "tcp", Source: nil, Addr: nil, Err: errno})
	}
	path := func(errno error) error {
		return fmt.Errorf("save theme: %w", &fs.PathError{Op: "write", Path: "theme.toml", Err: errno})
	}
	lookup := func(timeout bool) error {
		return &url.Error{Op: "Get", URL: "https://example.com", Err: &net.DNSError{
			UnwrapErr: nil, Err: "no such host", Name: "example.com", Server: "", IsTimeout: timeout,
			IsTemporary: false, IsNotFound: !timeout,
		}}
	}

	// tests lists each failure and the kind it reads as.
	tests := []struct {
		err  error
		name string
		want Kind
	}{
		{name: "none", err: nil, want: Unknown},
		{name: "unknown", err: errors.New("odd"), want: Unknown},
		{name: "sentinel", err: fmt.Errorf("scrobble: %w", sentinel), want: SignIn},
		{name: "mark", err: Mark(errors.New("yt-dlp: Failed to resolve"), Lookup), want: Lookup},
		{name: "outermost mark", err: Mark(fmt.Errorf("play: %w", sentinel), Forbidden), want: Forbidden},
		{name: "mark over the chain", err: Mark(path(syscall.ENOSPC), Unavailable), want: Unavailable},
		{name: "status", err: fmt.Errorf("stream: %w", Status(503)), want: ServerError},
		{name: "lookup", err: lookup(false), want: Lookup},
		{name: "lookup timeout", err: lookup(true), want: Timeout},
		{name: "refused", err: dial(syscall.ECONNREFUSED), want: Refused},
		{name: "network unreachable", err: dial(syscall.ENETUNREACH), want: Unreachable},
		{name: "host unreachable", err: dial(syscall.EHOSTUNREACH), want: Unreachable},
		{name: "disk full", err: path(syscall.ENOSPC), want: DiskFull},
		{name: "deadline", err: fmt.Errorf("probe: %w", context.DeadlineExceeded), want: Timeout},
		{name: "read deadline", err: fmt.Errorf("read: %w", os.ErrDeadlineExceeded), want: Timeout},
		{name: "missing file", err: path(fs.ErrNotExist), want: MissingFile},
		{name: "permission", err: path(syscall.EACCES), want: Permission},
		{
			name: "handshake", want: Certificate,
			err: &tls.CertificateVerificationError{UnverifiedCertificates: nil, Err: x509.UnknownAuthorityError{
				Cert: nil,
			}},
		},
		{name: "authority", err: fmt.Errorf("get: %w", x509.UnknownAuthorityError{Cert: nil}), want: Certificate},
		{name: "host name", err: x509.HostnameError{Certificate: nil, Host: "example.com"}, want: Certificate},
		{
			name: "invalid", want: Certificate,
			err: x509.CertificateInvalidError{Cert: nil, Reason: x509.Expired, Detail: ""},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Of(tt.err))
		})
	}
}

// TestMark covers the marked failure keeping the message and the chain of the failure it marks,
// a sentinel matching itself, and Mark returning nil for a nil failure.
func TestMark(t *testing.T) {
	t.Parallel()

	inner := errors.New("yt-dlp: Video unavailable")
	marked := Mark(fmt.Errorf("play: %w", inner), Unavailable)

	require.EqualError(t, marked, "play: yt-dlp: Video unavailable")
	require.ErrorIs(t, marked, inner)
	require.NoError(t, Mark(nil, Lookup))

	sentinel := New("the server does not allow this", Forbidden)
	require.EqualError(t, sentinel, "the server does not allow this")
	require.ErrorIs(t, fmt.Errorf("stream: %w", sentinel), sentinel)
	require.NotErrorIs(t, New("the server does not allow this", Forbidden), sentinel)
}
