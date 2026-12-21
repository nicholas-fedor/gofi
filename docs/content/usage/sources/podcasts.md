---
title: Podcasts
description: Follow podcasts by feed and resume episodes where you stopped
weight: 8
---

You manage podcasts from the shell. An episode shows in the queue and the player like any track.

```bash
gofi podcast add https://feeds.example.com/song-exploder.xml
gofi podcast list
gofi podcast episodes song exploder
gofi podcast play song exploder
gofi podcast play song exploder --episode 3
gofi podcast remove song exploder
```

You can shorten a podcast's name to any part of its title that no other podcast has.

`gofi podcast play` needs a running gofi. It picks an episode in this order:

1. The one you name with `--episode`. Use its number in `gofi podcast episodes` or part of its title
2. The newest one you stopped partway through
3. The newest one you have not finished

## Resuming

gofi saves your position in every episode and resumes there.

Episodes in a format that [cannot seek](../../queue/#seeking) start from the beginning.

## New Episodes

While gofi runs, it checks each feed every 6 hours. The `podcasts.refresh_hours` setting changes the interval. `gofi podcast refresh` checks now.

## Private Feeds

A private feed's address contains your access token. Quit gofi and pass `-` to type the address at a prompt. That leaves it out of your shell history.

```bash
gofi podcast add -
```

- Substack puts the token in the path. Add `--private` for those feeds.
- Patreon and Supercast put the token after a `?`. gofi recognizes those feeds.

gofi stores the address with your [credentials](../../credentials/). It does not go into the database.

## Importing and Exporting

gofi imports and exports OPML files. Most podcast apps support them.

```bash
gofi podcast import subscriptions.opml
gofi podcast export podcasts.opml
```

An export leaves out private feeds. `--with-credentials` includes them. The file then contains your access tokens.
