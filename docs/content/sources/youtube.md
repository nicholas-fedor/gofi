---
title: YouTube
description: Play YouTube and YouTube Music through yt-dlp, with no account, your browser's cookies, or a Google account for your playlists
weight: 7
---

gofi plays [YouTube](https://www.youtube.com) and [YouTube Music](https://music.youtube.com) through [yt-dlp](https://github.com/yt-dlp/yt-dlp), which you install. YouTube is off until you turn it on, and gofi never downloads yt-dlp or anything else for you.

## What it needs

- **yt-dlp**, kept current. YouTube changes often, and yt-dlp follows it in its releases, so when videos stop playing, update yt-dlp first, with `yt-dlp -U` or your package manager.
- **A JavaScript runtime**, which yt-dlp runs to solve YouTube's challenges, as [yt-dlp's EJS guide](https://github.com/yt-dlp/yt-dlp/wiki/EJS) explains: Deno 2.3.0 or newer, Node 22.0.0 or newer, QuickJS, or Bun 1.2.11 to 1.3.14. gofi turns all four on, and yt-dlp uses the first it finds, in that order. Deno is the one yt-dlp recommends.
- **yt-dlp-ejs**, the challenge scripts. yt-dlp's official releases bundle them. If you installed yt-dlp with pip or pipx, install it with its default dependencies, `pip install -U "yt-dlp[default]"`. A distribution's package may leave them out. gofi runs yt-dlp with `--ignore-config`, so a `--remote-components` line in your yt-dlp configuration does not reach it.
- **ffmpeg**, which decodes YouTube's Opus and AAC audio.

### What gofi doctor reports

`gofi doctor` checks all three, and each is a warning, never a failure, since gofi runs without YouTube:

```text
ok    yt-dlp      /usr/bin/yt-dlp 2026.08.19
ok    yt-dlp-ejs  0.8.0
ok    js runtime  deno 2.9.7, also node 24.4.0
```

| Check        | Warns when                                                                                                         |
|--------------|--------------------------------------------------------------------------------------------------------------------|
| `yt-dlp`     | It is not installed, `not installed, which YouTube needs`, or it does not run                                      |
| `yt-dlp-ejs` | yt-dlp loads no challenge scripts, `yt-dlp lists no yt-dlp-ejs, so its scripts for YouTube's challenges may be missing or out of date` |
| `js runtime` | None of deno, node, quickjs (`qjs`) or bun is installed, or none is a version yt-dlp supports, or Bun is newer than 1.3.14 |

doctor asks yt-dlp only for its version and its debug header, and each runtime only for its version, so it reaches nothing.

## Turning YouTube on

From the shell, with gofi closed:

```bash
gofi source add youtube
```

It checks that yt-dlp runs, adds a source called `YouTube`, unless you name it, and prints `Added YouTube, which plays YouTube through yt-dlp 2026.08.19. It shows in gofi from its next start.` While gofi runs it prints `gofi: already running: quit it first, then add YouTube`. `gofi source remove YouTube` turns it off and drops its videos from the queue.

With no flag, gofi reads YouTube as an anonymous viewer: search, links and public playlists, and nothing of your own. Two flags reach your account, and the next sections cover them:

| Flag                                     | Your playlists                  | Search and playback | gofi keeps                                                   |
|------------------------------------------|---------------------------------|---------------------|--------------------------------------------------------------|
| None                                     | None                            | Anonymous           | Nothing                                                      |
| `--cookies-from-browser BROWSER[:PROFILE]` | Through yt-dlp, from your browser | As you, through your browser's session | The browser and profile names, in the database |
| `--google`                               | Through the YouTube Data API    | Anonymous           | Your OAuth client and a refresh token, in the [secrets store](/security/) |

## What plays

- **Search.** `/` asks YouTube along with every other source in search. YouTube answers with videos, through yt-dlp's `ytsearch`, and playlists, through YouTube's search page with its playlist filter, up to 50 of each. YouTube Music's own search gives yt-dlp a song's title alone, so YouTube's search serves both.
- **Links** to a video, a playlist, a mix or a YouTube Music album, on `youtube.com`, `www.youtube.com`, `m.youtube.com`, `music.youtube.com` and `youtu.be`:
  - `https://www.youtube.com/watch?v=…`, `/shorts/…`, `/live/…` and `/embed/…`, and `https://youtu.be/…`
  - `https://www.youtube.com/playlist?list=…`, and a watch link with `&list=`, which plays the playlist from the video it names
  - `https://music.youtube.com/watch?v=…`, `/playlist?list=…` and `/browse/MPRE…` albums, which keep YouTube Music's song titles, artists and albums
- **`gofi play` with links**, while gofi runs, replaces the queue with what they name, as `gofi play https://youtu.be/dQw4w9WgXcQ` does. Links and files cannot be mixed in one command.

A playlist plays its first 1,000 videos. gofi leaves out premieres yet to start and the placeholders of private and deleted videos, and, without browser cookies, the videos that need an account, a membership or Premium.

gofi fetches a video's audio itself, in ranges of at most 10 MB, from the address yt-dlp resolves, and ffmpeg decodes it. Seeking finds the new position in the file's index, a WebM file's Cues or an MP4 file's sidx, and asks for the range from there. Live streams, and audio YouTube refuses to gofi, play through yt-dlp's own download instead, where a seek decodes from the start. Thumbnails are the cover art: a YouTube Music song's square cover when it has one, and the video's or the playlist's thumbnail otherwise.

## Browser cookies

yt-dlp can read your YouTube session from a browser you are signed in to, which brings your playlists, Liked Music and Liked Videos, and the videos that need an account, such as your own private videos, age-restricted ones, and members-only ones of the channels you belong to:

```bash
gofi source add youtube --cookies-from-browser firefox
gofi source add youtube --cookies-from-browser chrome:"Profile 1"
```

The browser is one yt-dlp supports: `brave`, `chrome`, `chromium`, `edge`, `firefox`, `opera`, `safari`, `vivaldi` or `whale`, in any case. The profile after the colon is optional, by name or path, and without it yt-dlp reads the profile the browser used last. Only the first colon separates them, so a Windows path keeps its own. gofi refuses a profile that starts with a dash or holds a control character, and `::`, which yt-dlp would read as a Firefox container. It prints `Added YouTube, which plays YouTube through yt-dlp 2026.08.19 with cookies from Firefox.`

gofi keeps only the browser and profile names, in the database, and never opens the secrets store for them. Every run of yt-dlp that reaches YouTube, for a search, a link, a playlist or a video, passes `--cookies-from-browser` with them, and yt-dlp reads the cookies itself. The cookies never pass through gofi, and gofi never uses `--cookies` with a cookie file, which would keep them in plain text.

Your playlists list Liked Music and Liked Videos first, then the playlists from your [Playlists](https://www.youtube.com/feed/playlists) page, in YouTube's order. `gofi source test YouTube` lists them and prints `YouTube works (yt-dlp 2026.08.19, cookies from Firefox, 14 playlists).`

## Google account

A Google account lists your playlists through the [YouTube Data API](https://developers.google.com/youtube/v3) with an OAuth client of your own in Google Cloud. It covers your library only: yt-dlp's OAuth sign-in [no longer works](https://github.com/yt-dlp/yt-dlp/wiki/Extractors#logging-in-with-oauth), so search and playback stay anonymous, and videos that need an account need browser cookies instead.

### Setting up your Google Cloud client

You do this once, at the [Google Cloud console](https://console.cloud.google.com), signed in with the Google account whose playlists you want:

1. **Choose a project.** Create one, such as `gofi`, or pick one of yours.
2. **Turn on the YouTube Data API v3.** In **APIs & Services**, open **Library**, search for **YouTube Data API v3**, and choose **Enable**.
3. **Set up the consent screen.** Open **Google Auth Platform**, then **Branding**, and choose **Get started** if it asks. Give the app a name and your email as the support email, choose **External** under **Audience**, give your email for contact, agree to the user data policy, and choose **Create**.
4. **Add yourself as a test user.** In **Audience**, under **Test users**, choose **Add users** and add your Google account.
5. **Add the scope.** In **Data Access**, choose **Add or Remove Scopes**, pick `.../auth/youtube.readonly`, and save. It is the only scope gofi asks for: a read-only view of your YouTube account, with no email or profile.
6. **Create the client.** In **Clients**, choose **Create client**, pick the **TVs and Limited Input devices** application type, name it, and choose **Create**. Keep the client ID and the client secret it shows. A client of the Desktop app type does not work, because Google refuses it in the device flow gofi signs in with.

### Signing in

From the shell, with gofi closed:

```console
$ gofi source add youtube --google
Client ID:
Client secret:
Go to www.google.com/device and enter:

  GQVQ-JKEC

Waiting for approval · expires in 30:00
Added YouTube (Google account · nick), which plays YouTube through yt-dlp 2026.08.19. It shows in gofi from its next start.
```

gofi asks for the client ID and secret on the terminal without showing them, and never takes them from a flag or the environment. Open [google.com/device](https://www.google.com/device) on any device, enter the code as shown, choose your account, and allow gofi to view your YouTube account. gofi waits until the code expires, after 30 minutes. If it expires first, gofi prints `the sign-in was not approved in time, run the command again`. A client ID or secret Google does not accept, or a client of the wrong type, ends with `the OAuth client was refused: check the client ID and secret, and that the client's type is TVs and Limited Input devices`.

The client ID, the client secret and the refresh token go to the [secrets store](/security/), one item each, and the database keeps your channel's name. The access token lives in memory and is renewed from the refresh token. `gofi source test YouTube` signs in with them, changes none, and prints `YouTube works (yt-dlp 2026.08.19, Google account · nick, 14 playlists).`

### Your playlists

Your playlists list Liked Music, Liked Videos, then the playlists you made, up to 1,000. The videos of your own and liked playlists come from the Data API too, without private and deleted ones, while any other playlist, such as one a search or a link found, comes through yt-dlp.

Liked Music, `LM`, is not in the Data API's documentation, though the API has served it with an OAuth token. gofi asks for it by ID each time, and lists it only when the API returns it, so it disappears rather than failing if Google stops serving it. Browser cookies list it through YouTube Music itself.

Each call costs one unit of the project's 10,000 a day: the channel, the liked playlists, each 50 playlists, each 50 videos of a playlist and their lengths. gofi never calls the API's search, which costs 100, since yt-dlp searches. When the project runs out, gofi says `the Google Cloud project used up its YouTube Data API quota for today`, and when the API is not turned on, `the YouTube Data API v3 is not enabled in the Google Cloud project`.

### The seven-day sign-in

While the app is in the **Testing** state, Google's sign-ins expire after a week: a project whose consent screen is for external users and whose publishing status is Testing is issued refresh tokens that expire in 7 days, as [Google's OAuth guide](https://developers.google.com/identity/protocols/oauth2#expiration) explains. The same holds for any test user's sign-in, as [Google's audience help](https://support.google.com/cloud/answer/15549945) says. After a week the test fails with `sign in again` and names the commands that sign in again:

```bash
gofi source remove YouTube
gofi source add youtube YouTube --google
```

To keep the sign-in, publish the app: in **Google Auth Platform**, open **Audience** and choose **Publish app**, so its status reads **In production**. Since `youtube.readonly` is a sensitive scope and the app is not verified, Google then shows its [unverified app screen](https://support.google.com/cloud/answer/7454865) before the consent screen when you sign in, which you, as the app's developer and only user, can go past. An unverified app is limited to 100 new users, which a client of your own never nears. A refresh token then lasts until you revoke it in your [Google account](https://myaccount.google.com/connections), or until it goes six months unused.

## Risks

- **Your account.** yt-dlp's own guide warns: "By using your account with yt-dlp, you run the risk of it being banned (temporarily or permanently)." Browser cookies sign every search and video in as you, so keep the request rate low, or use an account you can lose. A Google account carries no such risk for playback, which stays anonymous, but its Data API calls are signed in.
- **YouTube's terms.** YouTube's terms and developer policies do not allow playing its audio apart from its video, outside its own players.
- **No secret reaches yt-dlp.** Its command line holds fixed options, the browser and profile names in cookies mode, and the link or search after `--`, so neither a link nor a search can read as an option. The OAuth client, the tokens and the signed media addresses never appear in its arguments, in gofi's logs, in errors or over the remote control socket, and errors name a link's host at most.
