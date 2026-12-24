// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cause

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io/fs"
	"net"
	"os"
)

// Kind is what went wrong.
type Kind int

// marked is a failure with the kind it falls in.
type marked struct {
	// err is the failure, or nil for a sentinel made by [New].
	err error
	// text is the sentinel's message.
	text string
	// kind is what went wrong.
	kind Kind
}

// The kinds of what went wrong. Unknown is the zero value.
const (
	// Unknown is a failure of no kind gofi reads.
	Unknown Kind = iota
	// Lookup is a server name that was not found, such as a typo or a name a DNS filter blocks.
	Lookup
	// Refused is a server that refused the connection, such as one that is not running.
	Refused
	// Unreachable is a network or a host this computer has no route to, such as while offline.
	Unreachable
	// Timeout is a server that did not answer in time.
	Timeout
	// Certificate is a server whose TLS certificate this computer does not trust.
	Certificate
	// SignIn is a service that refused the credentials, which signing in again fixes.
	SignIn
	// Forbidden is a service that does not allow the account what it asked for.
	Forbidden
	// NotFound is a service that does not have what was asked for.
	NotFound
	// RateLimited is a service that limits the requests for now.
	RateLimited
	// ServerError is a service that failed on its side.
	ServerError
	// Unavailable is media that is not there to play, such as a removed or private video.
	Unavailable
	// MissingFile is a file or a folder that does not exist.
	MissingFile
	// Permission is a file or a folder this user may not read or write.
	Permission
	// DiskFull is a disk with no space left.
	DiskFull
	// NoYtdlp is a yt-dlp that is not installed, for what only yt-dlp plays or lists.
	NoYtdlp
	// YtdlpFailed is a yt-dlp that failed for a reason of its own.
	YtdlpFailed
)

// Of returns what went wrong in a failure. The outermost kind marked with [Mark], [New], or
// [Status] comes before what the standard library's errors in the chain say.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - Kind: what went wrong, or [Unknown].
func Of(err error) Kind {
	if err == nil {
		return Unknown
	}

	if mark, ok := errors.AsType[*marked](err); ok {
		return mark.kind
	}

	if status, ok := errors.AsType[*StatusError](err); ok {
		return status.kind()
	}

	if certificate(err) {
		return Certificate
	}

	if lookup, ok := errors.AsType[*net.DNSError](err); ok {
		if lookup.IsTimeout {
			return Timeout
		}

		return Lookup
	}

	return ofSystem(err)
}

// New returns a sentinel failure of a kind, for a package to define its own failures where it knows
// what went wrong.
//
// Parameters:
//   - text: the failure's message.
//   - kind: what went wrong.
//
// Returns:
//   - error: the sentinel, which [Of] reports as kind.
func New(text string, kind Kind) error {
	return &marked{err: nil, text: text, kind: kind}
}

// Mark returns a failure that [Of] reports as a kind, with the message and the chain of err.
//
// Parameters:
//   - err: the failure, or nil.
//   - kind: what went wrong.
//
// Returns:
//   - error: the marked failure, or nil for a nil err.
func Mark(err error, kind Kind) error {
	if err == nil {
		return nil
	}

	return &marked{err: err, text: "", kind: kind}
}

// Error returns the failure's message.
//
// Returns:
//   - string: the message.
func (m *marked) Error() string {
	if m.err == nil {
		return m.text
	}

	return m.err.Error()
}

// Unwrap returns the failure the mark is on.
//
// Returns:
//   - error: the failure, or nil for a sentinel.
func (m *marked) Unwrap() error {
	return m.err
}

// certificate reports whether a failure is a TLS certificate this computer does not trust.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the certificate was refused.
func certificate(err error) bool {
	_, handshake := errors.AsType[*tls.CertificateVerificationError](err)
	_, authority := errors.AsType[x509.UnknownAuthorityError](err)
	_, host := errors.AsType[x509.HostnameError](err)
	_, invalid := errors.AsType[x509.CertificateInvalidError](err)

	return handshake || authority || host || invalid
}

// ofSystem returns what went wrong in a failure the system reported, such as a refused connection
// or a missing file.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - Kind: what went wrong, or [Unknown].
func ofSystem(err error) Kind {
	var timeout interface{ Timeout() bool }

	switch {
	case refused(err):
		return Refused
	case unreachable(err):
		return Unreachable
	case diskFull(err):
		return DiskFull
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded),
		errors.As(err, &timeout) && timeout.Timeout():
		return Timeout
	case errors.Is(err, fs.ErrNotExist):
		return MissingFile
	case errors.Is(err, fs.ErrPermission):
		return Permission
	default:
		return Unknown
	}
}
