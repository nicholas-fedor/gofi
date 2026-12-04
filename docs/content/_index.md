---
title: gofi
description: A terminal music player for local files, Navidrome, Jellyfin and Plex servers, internet radio, podcasts, YouTube and SoundCloud
type: docs
cascade:
  type: docs
---

**gofi** plays your local music, your Navidrome, Jellyfin and Plex servers, internet radio, podcasts, YouTube and SoundCloud from one terminal window. Local files are indexed into a small database. Servers are browsed live, and a search asks every source at once.

```bash
gofi
```

Run with no arguments, gofi opens its terminal interface. The first run offers your music folder, the servers to add and a theme. The commands in the [CLI reference](/cli-reference/) control the running gofi from another terminal, such as `gofi play`, `gofi status` and `gofi next`, and change sources, stations and settings.

## Start here

{{< cards cols="2" >}}
  {{< card link="/getting-started/" title="Getting started" icon="download" subtitle="Install gofi, check the requirements and take the first run." >}}
  {{< card link="/tui/" title="The TUI" icon="desktop-computer" subtitle="Layouts, views, keys and the mouse." >}}
  {{< card link="/sources/" title="Sources" icon="server" subtitle="Music folders, Navidrome, Jellyfin, Plex, radio, podcasts, YouTube, SoundCloud and search." >}}
  {{< card link="/playback/" title="Playback" icon="play" subtitle="The queue, seeking, gapless playback, ReplayGain and output." >}}
{{< /cards >}}

## Everything else

{{< cards cols="3" >}}
  {{< card link="/settings/" title="Settings" icon="adjustments" >}}
  {{< card link="/themes/" title="Themes" icon="color-swatch" >}}
  {{< card link="/remote-control/" title="Remote control" icon="terminal" >}}
  {{< card link="/desktop/" title="Desktop integration" icon="bell" >}}
  {{< card link="/scrobbling/" title="Scrobbling" icon="chart-bar" >}}
  {{< card link="/security/" title="Security and privacy" icon="lock-closed" >}}
  {{< card link="/files/" title="Files and paths" icon="folder" >}}
  {{< card link="/troubleshooting/" title="Troubleshooting" icon="support" >}}
  {{< card link="/faq/" title="FAQ" icon="question-mark-circle" >}}
  {{< card link="/cli-reference/" title="CLI reference" icon="code" >}}
{{< /cards >}}

## License

gofi is licensed under the [GNU Affero General Public License v3.0 or later](https://github.com/nicholas-fedor/gofi/blob/main/LICENSE.md). [CONTRIBUTING.md](https://github.com/nicholas-fedor/gofi/blob/main/CONTRIBUTING.md) covers the development workflow, and [SECURITY.md](https://github.com/nicholas-fedor/gofi/blob/main/SECURITY.md) how to report a vulnerability.
