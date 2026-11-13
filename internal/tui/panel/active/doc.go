// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package active holds which of the TUI's sources is active and the generation of its requests,
// over the [sourcelist.Follower] that holds the sources and what the TUI learns of each. The tabs
// and views read it through [TabSources].
package active
