// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

// Notices tells which changes of the scrobbler's reports the user hears of. A service that fails
// while plays wait for it is told once in each stretch it fails, and told again the next time it
// fails with plays waiting after it worked. A service that refused the sign-in is told once,
// until it is linked again.
//
// It holds no lock, so only one goroutine may use it.
type Notices struct {
	// failing holds the services told of since they began to fail.
	failing map[string]bool
	// refused holds the services told of a refused sign-in.
	refused map[string]bool
}

// Notice is a change of a service the user hears of: plays that wait for it, or a refused
// sign-in.
type Notice struct {
	// Service names the service, such as [Lastfm].
	Service string
	// Queued counts the plays that wait for it, or is 0 for a refused sign-in.
	Queued int
	// Refused reports whether the service refused the sign-in.
	Refused bool
}

// NewNotices returns notices that have told of nothing yet.
//
// Returns:
//   - Notices: the notices.
func NewNotices() Notices {
	return Notices{failing: map[string]bool{}, refused: map[string]bool{}}
}

// Take returns what a report tells the user of, as the stretches since the last report change.
//
// Parameters:
//   - report: the scrobbler's latest report.
//
// Returns:
//   - []Notice: the notices, in the report's order, or none.
func (n *Notices) Take(report *Report) []Notice {
	var told []Notice

	for i := range report.Services {
		service := &report.Services[i]

		if service.Refused {
			if !n.refused[service.Service] {
				n.refused[service.Service] = true

				told = append(told, Notice{Service: service.Service, Queued: 0, Refused: true})
			}

			continue
		}

		delete(n.refused, service.Service)

		switch {
		case !service.Failing:
			delete(n.failing, service.Service)
		case service.Queued > 0 && service.Linked && service.On && !n.failing[service.Service]:
			n.failing[service.Service] = true

			told = append(told, Notice{Service: service.Service, Queued: service.Queued, Refused: false})
		default:
			// A failing service already told of, or one with nothing waiting, tells nothing.
		}
	}

	return told
}
