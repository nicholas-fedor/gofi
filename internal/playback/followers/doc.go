// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package followers runs what follows playback, such as the desktop integrations. [Supervise]
// subscribes a [Follower] to the controller's snapshots. It runs the follower again with a
// growing pause after it fails. An integration whose bus stopped then runs again once the bus
// does.
package followers
