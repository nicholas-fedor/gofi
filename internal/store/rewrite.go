// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"fmt"
)

// Rewrite rebuilds the database file with VACUUM, then checkpoints the write-ahead log and
// truncates it, so the bytes of rows that earlier writes deleted or overwrote no longer lie in
// the free space of the file or in its log. Run after a write that removes something private,
// such as a credential, it leaves only the rows there are. It runs on the writer outside any
// transaction. A reader that holds a snapshot keeps the log from being truncated until the
// reader ends, and the backups taken before migrations keep what they held.
//
// Parameters:
//   - ctx: bounds the rewrite and the checkpoint.
//
// Returns:
//   - error: [ErrReadOnly], or the rewrite or checkpoint failure.
func (s *Store) Rewrite(ctx context.Context) error {
	if s.writer == nil {
		return ErrReadOnly
	}

	_, err := s.writer.ExecContext(ctx, "VACUUM")
	if err != nil {
		return fmt.Errorf("rewrite database: %w", err)
	}

	_, err = s.writer.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	if err != nil {
		return fmt.Errorf("rewrite database: %w", err)
	}

	return nil
}
