// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scrobbling is the Scrobbling section of the Settings view.
//
// It shows how ListenBrainz and Last.fm are linked and whether plays go to them. Then it shows
// whether the music servers and radio-browser.info hear of their plays. A link row requests the
// link dialog from the caller, or for a linked service the question before an unlink, whose yes
// unlinks the service.
//
// The section reads the links each time it shows, and counts the queued plays from the scrobbler's
// latest report while it has one.
package scrobbling
