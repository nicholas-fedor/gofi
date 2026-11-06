// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package bus

import (
	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"
)

// The answer to a method call gofi could not carry out.
const (
	// FailedName is the D-Bus error name a client reads.
	FailedName = "org.freedesktop.DBus.Error.Failed"
	// failedCopy is what the client reads of it.
	failedCopy = "gofi could not do that"
)

// Failed answers a client whose method call failed. The client reads only that gofi could not do
// it, because the failure's detail can name files and addresses, and any process on the session
// bus can call. The log keeps the detail, at warning level.
//
// Parameters:
//   - err: the failure.
//   - method: the method the client called, for the log.
//   - log: receives the failure.
//
// Returns:
//   - *dbus.Error: the error for the client.
func Failed(err error, method string, log *zerolog.Logger) *dbus.Error {
	log.Warn().Err(err).Str(logMethod, method).Msg("a desktop control failed")

	return dbus.NewError(FailedName, []any{failedCopy})
}
