// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package favoritecli implements gofi favorite: it lists the favorites from the database, and
// marks and unmarks the current item, its album or artist, or a station. While gofi runs, the
// changes go through it over its socket, so the running gofi makes each change as the one writer
// of its database and takes its own current item. Otherwise the command opens a session of its
// own under the instance lock, and the current item is the saved queue's.
package favoritecli
