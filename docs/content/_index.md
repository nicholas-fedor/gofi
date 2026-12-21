---
title: gofi
layout: hextra-home
description: A terminal music player for all your music, wherever it lives
type: docs
cascade:
  type: docs
---

<div class="gofi-hero not-prose">
<img src="images/logo.svg" alt="The gofi logo" width="200" height="200" />

{{< hextra/hero-headline >}}
  gofi
{{< /hextra/hero-headline >}}

{{< hextra/hero-subtitle >}}
  A terminal music player for all your music, wherever it lives
{{< /hextra/hero-subtitle >}}

<div class="gofi-hero-actions">
{{< hextra/hero-button text="Get started" link="getting-started/" >}}
{{< hextra/hero-button text="Install" link="getting-started/install/" >}}
</div>
</div>

<div class="gofi-section">

{{< video name="demo" alt="gofi in Ghostty, from a grid of album covers to a search of every source and Dissolved Girl playing" >}}

</div>

<div class="gofi-section">

## What It Does

{{< hextra/feature-grid cols="3" >}}
  {{< hextra/feature-card title="Every source" icon="collection" subtitle="Your files, your music servers and streaming services share one library" >}}
  {{< hextra/feature-card title="One search" icon="search" subtitle="A search asks every source at once and shows each answer as it arrives" >}}
  {{< hextra/feature-card title="Covers in the terminal" icon="photograph" subtitle="Album art draws sharp through the kitty graphics protocol or sixel" >}}
  {{< hextra/feature-card title="Gapless and bit-perfect" icon="volume-up" subtitle="Each track plays gapless at its own sample rate" >}}
  {{< hextra/feature-card title="In the background" icon="desktop-computer" subtitle="gofi keeps playing without a terminal, and your media keys control it" >}}
  {{< hextra/feature-card title="Keys stay secret" icon="lock-closed" subtitle="Credentials live in your keyring or an encrypted file, never in the database or the logs" >}}
{{< /hextra/feature-grid >}}

</div>

<div class="gofi-section">

## Quick Start

```bash
go install github.com/nicholas-fedor/gofi@latest
gofi
```

The first run sets up your music and a theme. [Install](getting-started/install/) lists the release archives and the Linux packages.

</div>

<div class="gofi-section">

## Documentation

{{< cards cols="2" >}}
  {{< card link="getting-started/" title="Getting Started" icon="play" subtitle="Install gofi and take the first run" >}}
  {{< card link="sources/" title="Sources" icon="server" subtitle="Add your music folders, music servers and streaming services" >}}
  {{< card link="usage/" title="Usage" icon="book-open" subtitle="Everything gofi does once it plays" >}}
  {{< card link="reference/" title="Reference" icon="code" subtitle="Help when something goes wrong, and every command gofi has" >}}
{{< /cards >}}

</div>
