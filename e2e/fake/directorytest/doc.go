// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package directorytest serves a fake radio-browser.info server for tests, so no test sends a
// request to the real directory. The fake:
//   - lists a few stations.
//   - searches and ranks them.
//   - lists their tags, countries, and languages.
//   - counts the clicks it is sent.
package directorytest
