#!/bin/bash
# Records the demo for the docs site's home page and the README. It runs the gofi in bin/gofi as
# gofi serve on your own library, in Ghostty, so covers draw through the kitty graphics protocol.
#
# Ghostty runs in a private X display of its own (a nested Xwayland window on the desktop), where
# xdotool types the demo's keys and ffmpeg records the window.
#
# gofi runs on a copy of your database. Its cover cache and its socket are its own. Your queue and a
# running gofi stay as they are. Playback is real, but it goes to a PipeWire server that has no sound
# card.
#
# Usage: docs/demo/record.sh, from the repository's root, after task build. task docs:demo runs it.
#
# Requires Xwayland, ghostty, xdotool, ffmpeg, sqlite3, pipewire, pipewire-pulse, and wireplumber.

set -euo pipefail

readonly DISPLAY_NUMBER=":${DEMO_DISPLAY:-7}"
# The window is 160 by 51 cells of a 10 by 20 pixel font. That is wide enough for gofi's full layout
# and high enough for three whole rows of albums.
readonly COLUMNS_WIDE=160
readonly ROWS_HIGH=51
readonly SCREEN=1600x1040
# The recording is the terminal's area of the window, below Ghostty's tab bar and inside its edges.
readonly AREA_SIZE=1588x960
readonly AREA_AT=+4,48
readonly OUT=docs/static/images
# GitHub does not play the repository's videos in a README, so it gets an animated image.
readonly README_DEMO=.github/assets/demo.webp
readonly RAW=bin/demo-raw.mkv
readonly LIBRARY="${XDG_DATA_HOME:-$HOME/.local/share}/gofi/gofi.db"

pids=()
work=""
# Runs a command with the demo's own data, cache, state, and runtime directories.
demo=()

die() {
    echo "record.sh: $*" >&2
    exit 1
}

cleanup() {
    [ ${#demo[@]} -eq 0 ] || "${demo[@]}" ./bin/gofi quit >/dev/null 2>&1 || true
    for pid in "${pids[@]}"; do
        kill "$pid" 2>/dev/null || true
    done
    wait 2>/dev/null || true
    [ -z "$work" ] || rm -rf "$work"
}

# Starts a PipeWire server whose only output is silent. WirePlumber's policy profile links streams
# and opens no sound card.
silence() {
    mkdir -p "$work/config/pipewire/pipewire.conf.d"
    cat >"$work/config/pipewire/pipewire.conf.d/silent.conf" <<'EOC'
context.objects = [
    { factory = adapter
      args = {
          factory.name = support.null-audio-sink
          node.name = silent
          media.class = Audio/Sink
          audio.position = [ FL FR ]
      }
    }
]
EOC

    local server
    for server in "pipewire" "wireplumber --profile policy" "pipewire-pulse"; do
        # The arguments are split on purpose.
        # shellcheck disable=SC2086
        "${demo[@]}" XDG_CONFIG_HOME="$work/config" DBUS_SESSION_BUS_ADDRESS="unix:path=$work/run/bus" \
            $server >/dev/null 2>&1 &
        pids+=("$!")
        sleep 1
    done
    # Without the server, playback could reach the sound card.
    [ -S "$work/run/pulse/native" ] || die "the silent PipeWire server did not start"
}

# Types keys into the nested display, then waits.
#   $1: seconds to wait after the keys.
#   $@: xdotool key names.
keys() {
    local -r wait="$1"
    shift
    DISPLAY="$DISPLAY_NUMBER" xdotool key --delay 250 "$@"
    sleep "$wait"
}

# Types text into the nested display, a key at a time, then waits.
#   $1: seconds to wait after the text.
#   $2: the text.
text() {
    DISPLAY="$DISPLAY_NUMBER" xdotool type --delay 180 "$2"
    sleep "$1"
}

main() {
    local tool window

    for tool in Xwayland ghostty xdotool ffmpeg sqlite3 pipewire pipewire-pulse wireplumber; do
        command -v "$tool" >/dev/null || die "$tool is required"
    done
    [ -x bin/gofi ] || die "bin/gofi is missing. Run task build first."
    [ -f "$LIBRARY" ] || die "$LIBRARY is missing"

    work="$(mktemp -d)"
    trap cleanup EXIT
    mkdir -p "$work"/{data,cache,state,run}
    chmod 700 "$work/run"
    demo=(env GOFI_DATA_DIR="$work/data" XDG_CACHE_HOME="$work/cache" XDG_STATE_HOME="$work/state"
        XDG_RUNTIME_DIR="$work/run")

    # The copy starts with nothing in the queue. It sends no plays that still wait to be scrobbled.
    sqlite3 "file:$LIBRARY?mode=ro" "VACUUM INTO '$work/data/gofi.db'"
    sqlite3 "$work/data/gofi.db" \
        "DELETE FROM queue; DELETE FROM player_state; DELETE FROM scrobble_queue"

    silence

    Xwayland "$DISPLAY_NUMBER" -geometry "$SCREEN" -decorate -noreset -nolisten tcp >/dev/null 2>&1 &
    pids+=("$!")
    sleep 2

    "${demo[@]}" setsid -f ./bin/gofi serve </dev/null >/dev/null 2>&1
    sleep 2

    env -u WAYLAND_DISPLAY "${demo[@]}" DISPLAY="$DISPLAY_NUMBER" GDK_BACKEND=x11 ghostty \
        --gtk-single-instance=false --confirm-close-surface=false \
        --window-decoration=none --gtk-titlebar=false \
        --window-width="$COLUMNS_WIDE" --window-height="$ROWS_HIGH" \
        -e "$PWD/bin/gofi" >/dev/null 2>&1 &
    pids+=("$!")
    sleep 5

    window="$(DISPLAY="$DISPLAY_NUMBER" xdotool search --onlyvisible --class ghostty | head -n 1)"
    [ -n "$window" ] || die "Ghostty did not open"

    # The pointer highlights nothing on the window's bottom edge.
    DISPLAY="$DISPLAY_NUMBER" xdotool mousemove 800 998

    # The recording starts on the albums as a grid. The wait lets the empty cache fill with covers.
    keys 10 2 v

    mkdir -p bin
    ffmpeg -loglevel error -y -f x11grab -draw_mouse 0 -framerate 30 -video_size "$AREA_SIZE" \
        -i "$DISPLAY_NUMBER$AREA_AT" \
        -c:v libx264 -preset ultrafast -qp 0 "$RAW" &
    local recorder="$!"
    sleep 2

    keys 1.5 Right Right
    # One search asks every source at once. Its first answer, the track in the music folders,
    # plays.
    keys 0.5 slash
    text 4 "dissolved girl"
    keys 1.5 Down
    keys 3 Return
    # The Now playing view, once search closes, then the album at the track.
    keys 1 Escape Escape
    keys 5 o
    keys 4 period

    kill -INT "$recorder"
    wait "$recorder" || true

    mkdir -p "$OUT"
    ffmpeg -loglevel error -y -i "$RAW" -c:v libvpx-vp9 -crf 34 -b:v 0 -row-mt 1 -an "$OUT/demo.webm"
    ffmpeg -loglevel error -y -i "$RAW" -c:v libx264 -crf 24 -preset slow -pix_fmt yuv420p \
        -movflags +faststart -an "$OUT/demo.mp4"
    # The poster shows the covers, before the video plays or where it cannot.
    ffmpeg -loglevel error -y -ss 1 -i "$RAW" -frames:v 1 -c:v libwebp -quality 85 "$OUT/demo.webp"
    ffmpeg -loglevel error -y -i "$RAW" -vf fps=10,scale=1200:-1:flags=lanczos \
        -c:v libwebp_anim -quality 80 -compression_level 6 -loop 0 -an "$README_DEMO"
    rm -f "$RAW"
    docs/demo/social.sh
}

main "$@"
