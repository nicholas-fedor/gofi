// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// backoff paces the redials of a dropped station, waiting before the first and doubling the wait
// after each failure, up to limit. The redials give up once giveUp has passed since the drop.
type backoff struct {
	// first is the wait before the first redial.
	first time.Duration
	// limit is the longest wait.
	limit time.Duration
	// giveUp is how long after the drop the redials give up.
	giveUp time.Duration
	// stall is how long a new connection may take to send its first audio.
	stall time.Duration
	// headers is how long a station may take to answer a request with its response headers.
	headers time.Duration
}

// Redialing a dropped station.
const (
	// redialFirst is the wait before the first redial.
	redialFirst = time.Second
	// redialLimit is the longest wait between redials.
	redialLimit = 30 * time.Second
	// redialGiveUp is how long after a drop the redials give up.
	redialGiveUp = 2 * time.Minute
	// redialStall is how long a new connection may take to send its first audio.
	redialStall = 10 * time.Second
	// answerHeaders is how long a station may take to answer with its response headers. It is far
	// below the HTTP client's own limit, which suits servers that work before they answer.
	answerHeaders = 15 * time.Second
	// redialPrime is how much audio a new connection must send to count as connected.
	redialPrime = 4 << 10
	// backoffFactor is how much longer each wait is than the one before.
	backoffFactor = 2
)

var (
	// errDropped ends a station whose connection dropped and that did not answer again within
	// two minutes.
	errDropped = errors.New("the station stopped answering")
	// errSilent is returned for a new connection that ends before it sends any audio.
	errSilent = errors.New("the station sent no audio")
)

// answer connects to a station and waits for its first audio. A station that answers but sends
// nothing fails within the source's stall wait of 10 seconds, whether it is opened or redialed.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the station's stream URL.
//   - feed: receives the titles, the station's feed across its redials.
//
// Returns:
//   - *connection: the connection, with its first audio read ahead.
//   - error: a failure that says the station sent no audio, for a connection that sends none, or
//     the connect failure.
func (s *Source) answer(ctx context.Context, ref string, feed *audio.LiveFeed) (*connection, error) {
	log := zerolog.Ctx(ctx)
	start := time.Now()

	conn, err := s.connect(ctx, ref, feed)
	if err != nil {
		log.Debug().Err(err).Dur("after", time.Since(start)).Msg("a station did not answer")

		return nil, err
	}

	answered := time.Since(start)
	waitCtx, cancel := context.WithTimeout(ctx, s.backoff.stall)

	err = conn.ahead.Prime(waitCtx, redialPrime)

	cancel()

	if err != nil || conn.ahead.Buffered() == 0 {
		_ = conn.ahead.Close()

		log.Debug().Dur("answered", answered).Dur("after", time.Since(start)).Msg("a station sent no audio")

		return nil, errSilent
	}

	log.Debug().Stringer("format", conn.stream.Codec).Dur("answered", answered).Dur("audio", time.Since(start)).
		Msg("a station answered")

	return conn, nil
}

// redial connects to a dropped station again and waits longer after each failure.
//
// It gives up once the source's give-up time of two minutes has passed since the drop. A connection
// counts only once it sends audio, so a station that answers and hangs up at once keeps failing.
//
// Parameters:
//   - ctx: ends the redials, and bounds the new stream for as long as it plays.
//   - ref: the station's stream URL.
//   - feed: receives the titles, the station's feed across its redials.
//
// Returns:
//   - *audio.Stream: the new connection's audio, read ahead.
//   - error: a failure for a station that did not answer again within two minutes, wrapping the
//     last failure, or ctx's error.
func (s *Source) redial(ctx context.Context, ref string, feed *audio.LiveFeed) (*audio.Stream, error) {
	dropped := time.Now()
	wait := s.backoff.first

	for {
		timer := time.NewTimer(wait)

		select {
		case <-ctx.Done():
			timer.Stop()

			return nil, fmt.Errorf("redial station: %w", ctx.Err())
		case <-timer.C:
		}

		opened, err := s.answer(ctx, ref, feed)
		if err == nil {
			return opened.stream, nil
		}

		if ctx.Err() != nil {
			return nil, fmt.Errorf("redial station: %w", ctx.Err())
		}

		// The attempt logged its own failure.
		if time.Since(dropped) >= s.backoff.giveUp {
			return nil, fmt.Errorf("%w: %w", errDropped, err)
		}

		wait = min(wait*backoffFactor, s.backoff.limit)
	}
}
