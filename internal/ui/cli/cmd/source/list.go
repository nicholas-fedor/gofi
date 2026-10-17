// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// listSources writes one line per source: name, kind, address and user, then "not in search"
// for a source a search of every source leaves out.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//
// Returns:
//   - error: the query or write failure.
func listSources(ctx context.Context, out io.Writer, sess *session.Session) error {
	all, err := accounts.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if len(all) == 0 {
		return output.Line(out, "No sources yet. Add one with gofi source add.\n")
	}

	table := output.NewTable(out)

	for _, acct := range all {
		cells := []string{acct.Name, acct.Kind, acct.URL, acct.User}
		if !acct.InSearch {
			cells = append(cells, notInSearch)
		}

		table.Row(cells...)
	}

	return table.Flush()
}
