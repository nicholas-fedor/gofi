// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// boardSource is a source that joins the Sources board's, with the account its details come from.
type boardSource struct {
	// src is the source.
	src source.Connection
	// acct is its account.
	acct accounts.Account
}

// The fake is the searcher of a connected server.
var _ source.Searcher = (*accountstest.TestedServer)(nil)

// youtubeBoardSource returns the YouTube source of the YouTube card boards, connected, with the
// account its details come from.
//
// Parameters:
//   - acct: the account, which records the ways the source signs in.
//
// Returns:
//   - boardSource: the source and its account.
func youtubeBoardSource(acct accounts.Account) boardSource {
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}

	return boardSource{
		src: source.Connection{
			Browser: nil, Searcher: tested, Check: tested.Check, Test: tested.Test, Err: nil, Key: boardYouTubeKey,
			Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube", Host: youtubeHost, Status: source.StatusConnected, InSearch: true,
			PlaylistsOnly: true,
		},
		acct: acct,
	}
}
