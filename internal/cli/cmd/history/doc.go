// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package history holds the history command.
//
// It lists the plays from the database, newest first, and clears them once the user confirms. The
// clear goes through the running gofi, the one writer of its database, or else through a session of
// the command's own under the instance lock.
package history
