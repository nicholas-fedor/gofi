// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"io"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// plainWarning is the line an add or an edit prints before it logs in to a server at plain http
// outside a private network.
const plainWarning = "Warning: the address is plain http outside a private network, so credentials travel " +
	"unencrypted. Use https if the server offers it.\n"

// warnPlain prints a warning that credentials travel unencrypted when a server's address is plain
// http to a host that may be public. LAN servers often have no TLS, so plain http to a private
// address or a local name prints nothing.
//
// Parameters:
//   - out: where the warning goes.
//   - rawURL: the server address.
//
// Returns:
//   - error: the write failure.
func warnPlain(out io.Writer, rawURL string) error {
	if !httpx.PlainPublic(rawURL) {
		return nil
	}

	return output.Line(out, plainWarning)
}
