// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// unknownTrack marks a server's not found as [sources.ErrUnknownTrack], and returns any other error as
// it is.
//
// Parameters:
//   - err: the call failure, or nil.
//   - notFound: the not found error of the server's kind.
//
// Returns:
//   - error: err, wrapped with [sources.ErrUnknownTrack] when it matches notFound.
func unknownTrack(err, notFound error) error {
	if errors.Is(err, notFound) {
		return fmt.Errorf("%w: %w", sources.ErrUnknownTrack, err)
	}

	return err
}
