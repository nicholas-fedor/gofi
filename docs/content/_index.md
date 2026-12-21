---
title: gofi
description: A terminal music player for local files, Navidrome, Jellyfin and Plex servers, internet radio, podcasts, YouTube, YouTube Music and SoundCloud
type: docs
cascade:
  type: docs
---

**gofi** plays your local music, your Navidrome, Jellyfin and Plex servers, internet radio, podcasts, YouTube, YouTube Music and SoundCloud from one terminal window. Local files are indexed into a small database. gofi keeps a copy of each server's album and track lists there too, so they scroll as fast as your own files. Streaming services are browsed live, and a search asks every source at once.

```bash
gofi
```

Run with no arguments, gofi opens its terminal interface. The first run offers your music folder, the servers to add and a theme. The commands in the [CLI reference](reference/cli-reference/) control the running gofi from another terminal, such as `gofi play`, `gofi status` and `gofi next`, and change sources, stations and settings.

## Start Here

{{< cards cols="2" >}}
  {{< card link="getting-started/" title="Getting Started" icon="download" subtitle="Install gofi, check the requirements and take the first run." >}}
  {{< card link="usage/tui/" title="The TUI" icon="desktop-computer" subtitle="Layouts, views, keys and the mouse." >}}
  {{< card link="sources/" title="Sources" icon="server" subtitle="Music folders, Navidrome, Jellyfin, Plex, radio, podcasts, YouTube, SoundCloud and search." >}}
  {{< card link="usage/playback/" title="Playback" icon="play" subtitle="The queue, seeking, gapless playback, ReplayGain and output." >}}
{{< /cards >}}

## Everything Else

{{< cards cols="3" >}}
  {{< card link="usage/settings/" title="Settings" icon="adjustments" >}}
  {{< card link="usage/themes/" title="Themes" icon="color-swatch" >}}
  {{< card link="usage/remote-control/" title="Remote Control" icon="terminal" >}}
  {{< card link="usage/desktop/" title="Desktop Integration" icon="bell" >}}
  {{< card link="usage/scrobbling/" title="Scrobbling" icon="chart-bar" >}}
  {{< card link="reference/security/" title="Security and Privacy" icon="lock-closed" >}}
  {{< card link="reference/files/" title="Files and Paths" icon="folder" >}}
  {{< card link="reference/troubleshooting/" title="Troubleshooting" icon="support" >}}
  {{< card link="reference/faq/" title="FAQ" icon="question-mark-circle" >}}
  {{< card link="reference/cli-reference/" title="CLI Reference" icon="code" >}}
{{< /cards >}}

## License

gofi is licensed under the [GNU Affero General Public License v3.0 or later](https://github.com/nicholas-fedor/gofi/blob/main/LICENSE.md). [CONTRIBUTING.md](https://github.com/nicholas-fedor/gofi/blob/main/CONTRIBUTING.md) covers the development workflow, and [SECURITY.md](https://github.com/nicholas-fedor/gofi/blob/main/SECURITY.md) how to report a vulnerability.
