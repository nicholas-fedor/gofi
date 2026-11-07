// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcasttest serves a fake podcast host for tests. [Host] serves one podcast's feed and
// its episodes with byte ranges, and counts the requests for part of an episode.
package podcasttest
