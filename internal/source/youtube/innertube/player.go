// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
)

// Audio is one audio format of a video.
//
// Its URL is signed, so it lives in memory only.
type Audio struct {
	// URL is the signed address of the file.
	URL string
	// ID is the format's ID, such as 251, which yt-dlp gives the same format.
	ID string
	// Extension is the file extension of the format, webm for Opus or m4a for AAC.
	Extension string
	// Agent is the User-Agent header the file is requested with.
	Agent string
	// Size is the file's size in bytes.
	Size int64
	// Duration is the length of the audio.
	Duration time.Duration
}

// unplayable is the failure for a video YouTube does not play for an anonymous viewer.
type unplayable struct {
	// kind is the refusal YouTube's reason names, or nil.
	kind error
	// reason is what YouTube says of it.
	reason string
}

// container is an audio container and codec gofi plays.
type container struct {
	// from is the app whose answer has files of it to read by ranges.
	from *app
	// mime starts the formats' MIME type.
	mime string
	// extension is the file extension.
	extension string
}

const (
	// statusOK is the status of a video that plays.
	statusOK = "OK"
	// originalTrack ends the name of the audio track a video was posted with. The others are dubbed
	// or describe the picture.
	originalTrack = "original"
	// stereo is the most channels of a format gofi picks, which leaves out surround sound.
	stereo = 2
)

var (
	// headset is YouTube's app for Apple's visionOS. It gets a video's Opus files, and only with a
	// visitor ID.
	headset = app{
		Name: "VISIONOS", Version: "1.02", Language: language, DeviceMake: "Apple", DeviceModel: "RealityDevice17,1",
		OSName: "visionOS", OSVersion: "26.5.23O471", Visitor: "", id: "101",
		agent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_7_3) AppleWebKit/605.1.15 (KHTML, like Gecko) " +
			"Version/26.0 Safari/605.1.15",
		identified: true,
	}
	// producer is YouTube's app for the people who post videos. It gets a video's AAC files, and
	// plays the videos made for children, which the headset does not.
	producer = app{
		Name: "IOS_PRODUCER", Version: "0.147.945", Language: language, DeviceMake: "Apple", DeviceModel: "iPhone16,2",
		OSName: "iPhone", OSVersion: "18.3.2.22D82", Visitor: "", id: "92",
		agent:      "com.google.ios.youtubeproducer/0.147.945 (iPhone16,2; U; CPU iOS 18_3_2 like Mac OS X;)",
		identified: false,
	}
	// containers lists what gofi plays, the best sound first. At YouTube's 128 kbit/s, Opus keeps
	// the treble that AAC cuts off at 16 kHz.
	containers = [...]container{
		{from: &headset, mime: "audio/webm; codecs=\"opus\"", extension: "webm"},
		{from: &producer, mime: "audio/mp4; codecs=\"mp4a", extension: "m4a"},
	}
)

// Error describes the refusal.
//
// Returns:
//   - string: YouTube's reason.
func (u *unplayable) Error() string {
	return "YouTube does not play the video: " + u.reason
}

// Unwrap returns the refusal the reason names.
//
// Returns:
//   - error: the refusal, or nil.
func (u *unplayable) Unwrap() error {
	return u.kind
}

// Audio reads the audio formats of a video.
//
// It asks two of YouTube's apps at once, since one gets Opus and the other AAC. YouTube may refuse a
// part of a file, which the caller finds out by reading the file's end.
//
// Parameters:
//   - ctx: bounds the requests.
//   - video: the video ID.
//
// Returns:
//   - []Audio: the best Opus file and the best AAC file, or the one YouTube gives.
//   - error: the requests' failure, what [refusal.Of] reads in the reason of a video that does not play,
//     or an error for one that is live or has no such reason. It matches [refusal.ErrUnavailable] only when
//     no app failed for a reason that may pass.
func (c *Client) Audio(ctx context.Context, video string) ([]Audio, error) {
	answers, err := c.players(ctx, video)
	if err != nil {
		return nil, err
	}

	found := filesOf(answers)
	if len(found) == 0 {
		return nil, fmt.Errorf("%w: no audio file", errUnreadable)
	}

	return found, nil
}

// ask requests a video as one of YouTube's apps.
//
// Parameters:
//   - ctx: bounds the requests.
//   - from: the app.
//   - video: the video ID.
//
// Returns:
//   - *playerAnswer: the video.
//   - error: the request's failure, or an error for a video that does not play, which matches what
//     [refusal.Of] reads in YouTube's reason.
func (c *Client) ask(ctx context.Context, from *app, video string) (*playerAnswer, error) {
	sender := *from

	if from.identified {
		var err error

		sender.Visitor, err = c.visitorID(ctx)
		if err != nil {
			return nil, err
		}
	}

	var ask request

	ask.VideoID, ask.ContentCheckOK, ask.RacyCheckOK = video, true, true

	answer := new(playerAnswer)

	err := c.post(ctx, &sender, endpointPlayer, &ask, answer)
	if err != nil {
		return nil, err
	}

	if answer.PlayabilityStatus.Status != statusOK {
		reason := answer.PlayabilityStatus.Reason

		return nil, &unplayable{kind: refusal.Of(reason), reason: reason}
	}

	// An answer about another video is no answer.
	if answer.VideoDetails.VideoID != video {
		return nil, fmt.Errorf("%w: another video", errUnreadable)
	}

	return answer, nil
}

// players requests a video as each app gofi plays a container of, all at once.
//
// Parameters:
//   - ctx: bounds the requests.
//   - video: the video ID.
//
// Returns:
//   - []*playerAnswer: the answers in the containers' order, nil for an app that failed.
//   - error: when every app failed, the failures, or the one they share.
func (c *Client) players(ctx context.Context, video string) ([]*playerAnswer, error) {
	var (
		answers  [len(containers)]*playerAnswer
		failures [len(containers)]error
		wg       sync.WaitGroup
	)

	for i := range containers {
		wg.Go(func() {
			answers[i], failures[i] = c.ask(ctx, containers[i].from, video)
		})
	}

	wg.Wait()

	if !slices.ContainsFunc(answers[:], func(one *playerAnswer) bool { return one != nil }) {
		return nil, unplayed(failures[:])
	}

	return answers[:], nil
}

// unplayed returns why no app gave a video. It tells a reason that the apps share once.
//
// YouTube refuses some videos in one app and plays them in another, such as those made for children. The
// result matches [refusal.ErrUnavailable] only when no app failed for a reason that may pass.
//
// Parameters:
//   - failures: why each app failed, one at least.
//
// Returns:
//   - error: the failures.
func unplayed(failures []error) error {
	undecided := slices.ContainsFunc(failures, passing)

	var failed error

	for _, next := range failures {
		refused, ok := errors.AsType[*unplayable](next)
		if ok && undecided && errors.Is(refused, refusal.ErrUnavailable) {
			next = &unplayable{kind: nil, reason: refused.reason}
		}

		switch {
		case failed == nil:
			failed = next
		case next.Error() != failed.Error():
			failed = fmt.Errorf("%w, %w", failed, next)
		default:
			// The apps share the reason.
		}
	}

	return failed
}

// passing reports whether an app may still play a video after it failed.
//
// Parameters:
//   - failure: why it failed.
//
// Returns:
//   - bool: whether YouTube gave no answer about the video, or limits the requests for now.
func passing(failure error) bool {
	_, refused := errors.AsType[*unplayable](failure)

	return !refused || cause.Of(failure) == cause.RateLimited
}

// best returns the container's file with the most bits per second, in the language the video was
// posted with.
//
// Parameters:
//   - answer: the answer of the container's app, or nil.
//
// Returns:
//   - Audio: the file.
//   - bool: whether there is one.
func (k *container) best(answer *playerAnswer) (Audio, bool) {
	if answer == nil || answer.VideoDetails.IsLive {
		return Audio{}, false
	}

	var best *adaptiveFormat

	for i := range answer.StreamingData.AdaptiveFormats {
		format := &answer.StreamingData.AdaptiveFormats[i]
		if !strings.HasPrefix(format.MimeType, k.mime) || !format.plays() {
			continue
		}

		if best == nil || format.AverageBitrate > best.AverageBitrate {
			best = format
		}
	}

	if best == nil {
		return Audio{}, false
	}

	length, _ := audio.FrameTime(best.ApproxDurationMs, int(time.Second/time.Millisecond))

	return Audio{
		URL: best.URL, ID: strconv.Itoa(best.Itag), Extension: k.extension, Agent: k.from.agent,
		Size: best.ContentLength, Duration: length,
	}, true
}

// plays reports whether gofi plays the format. It does for a file in stereo or mono, as loud as it
// was posted, in the language it was posted in.
//
// Returns:
//   - bool: whether the format is such a file.
func (f *adaptiveFormat) plays() bool {
	original := f.AudioTrack.ID == "" || strings.HasSuffix(f.AudioTrack.DisplayName, originalTrack)

	return f.URL != "" && f.ContentLength > 0 && f.AudioChannels <= stereo && !f.IsDRC && original
}

// filesOf returns the best file of each container gofi plays.
//
// Parameters:
//   - answers: the answers in the containers' order, nil for an app that failed.
//
// Returns:
//   - []Audio: the files, the best sound first, or none.
func filesOf(answers []*playerAnswer) []Audio {
	var found []Audio

	for i := range containers {
		file, ok := containers[i].best(answers[i])
		if ok {
			found = append(found, file)
		}
	}

	return found
}
