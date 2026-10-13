// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package historycli implements gofi history: it lists the plays from the database, newest
// first, and clears them once the user confirms. While gofi runs, the clear goes through it over
// its socket, so the running gofi makes it as the one writer of its database. Otherwise the
// command opens a session of its own under the instance lock.
package historycli
