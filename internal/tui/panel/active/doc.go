// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package active holds which of the TUI's sources is active and the generation of its requests,
// over the [sourcelist.Follower] that holds the sources and what the TUI learns of each.
//
// The tabs and views read the sources through [TabSources]. [Listed] lists them as the sidebar
// shows them, with the source it marks.
package active
