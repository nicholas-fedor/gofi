// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package login is how a YouTube source records the way it reaches the user's account: through a
// browser's cookies, a Google account, both or neither. The driver records and reads it through
// this package, and the frontends read it without the driver, such as the YouTube form an edit
// shows and the source's card.
package login
