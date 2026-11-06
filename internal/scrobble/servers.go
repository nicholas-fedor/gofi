// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// serverSender reports to the music server the plays of its own tracks.
type serverSender struct {
	// server is the server.
	server source.Reporter
}

var _ Sender = serverSender{server: nil}

// Playing shows the play as playing now on the server.
//
// Parameters:
//   - ctx: bounds the calls.
//   - play: the play.
//
// Returns:
//   - error: the call failure.
func (s serverSender) Playing(ctx context.Context, play *Play) error {
	err := s.server.ReportPlaying(ctx, &source.Play{
		At: play.At, Ref: play.Track.Ref, Title: play.Track.Title, Position: 0, Length: play.Track.Length,
	})
	if err != nil {
		return fmt.Errorf("now playing: %w", err)
	}

	return nil
}

// Submit adds each play to the server's play counts, one call each. A track the server does not
// have is dropped.
//
// Parameters:
//   - ctx: bounds the calls.
//   - plays: the plays.
//
// Returns:
//   - []Outcome: the outcome of each play up to the first failure.
//   - error: the first failure other than an unknown track.
func (s serverSender) Submit(ctx context.Context, plays []Play) ([]Outcome, error) {
	outcomes := make([]Outcome, 0, len(plays))

	for i := range plays {
		err := s.server.ReportPlayed(ctx, &source.Play{
			At: plays[i].At, Ref: plays[i].Track.Ref, Title: plays[i].Track.Title, Position: 0,
			Length: plays[i].Track.Length,
		})

		switch {
		case errors.Is(err, source.ErrUnknownTrack):
			outcomes = append(outcomes, OutcomeDropped)
		case err != nil:
			return outcomes, err //nolint:wrapcheck // The server names the call.
		default:
			outcomes = append(outcomes, OutcomeSent)
		}
	}

	return outcomes, nil
}

// stopped clears the play from playing now on the server. Only a music server hears of a stop.
//
// Parameters:
//   - ctx: bounds the calls.
//   - play: the play.
//   - position: how far the track played.
//
// Returns:
//   - error: the call failure.
func (s serverSender) stopped(ctx context.Context, play *Play, position time.Duration) error {
	err := s.server.ReportStopped(ctx, &source.Play{
		At: play.At, Ref: play.Track.Ref, Title: play.Track.Title, Position: position, Length: play.Track.Length,
	})
	if err != nil {
		return fmt.Errorf("stopped: %w", err)
	}

	return nil
}
