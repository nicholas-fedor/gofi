// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package availability tells whether what gofi's libraries list can still play. A track can play
// while its source is there and holds it. An album or an artist can play while its source is
// there. A station can play while the user keeps it. It is the one place that reads the accounts,
// the episodes, the stations and the local files for the libraries.
package availability
