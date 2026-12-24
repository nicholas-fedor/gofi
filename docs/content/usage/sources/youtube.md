---
title: YouTube
description: Play YouTube and YouTube Music with or without an account
weight: 5
---

gofi needs [ffmpeg](https://ffmpeg.org) to play YouTube and YouTube Music. An account and [yt-dlp](#yt-dlp) are optional.

> [!WARNING]
> YouTube's terms do not allow playing its audio outside its own players. yt-dlp also warns that using your account with it can get the account banned.

## yt-dlp

gofi uses yt-dlp for:

- Browser cookies
- Live streams
- Videos that gofi cannot get from YouTube directly

Install these to use it:

- **[yt-dlp](https://github.com/yt-dlp/yt-dlp).** Update it first when live streams or browser cookies stop working.
- **A JavaScript runtime.** yt-dlp recommends [Deno](https://deno.com). Its [EJS guide](https://github.com/yt-dlp/yt-dlp/wiki/EJS) lists the others and the versions it supports.
- **yt-dlp-ejs.** Official yt-dlp releases include it. With pip, install `yt-dlp[default]`. A distribution's package may leave it out.

`gofi doctor` checks all three. Testing the source also tries yt-dlp on a video.

## Choosing an Account

|                                 | No account | Browser cookies | Google account               |
|---------------------------------|------------|-----------------|------------------------------|
| Search and links                | Yes        | Yes             | Yes                          |
| Liked videos and music          | No         | Yes             | Yes                          |
| Your playlists                  | No         | Yes             | The ones you made            |
| Watch Later and History         | No         | Yes             | No                           |
| Private and members-only videos | No         | Yes             | No                           |
| Needs yt-dlp                    | No         | Yes             | No                           |
| Setup                           | None       | Pick a browser  | Create a Google Cloud client |

Browser cookies and a Google account work together. gofi then uses the Google account for your playlists because it is faster.

## Adding YouTube

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `7` for the Sources view.
2. Press `n`.
3. Choose **YouTube**.
4. Check **Browser cookies**, **Google account**, both, or neither.
5. Choose **Add source**.

{{< /tab >}}
{{< tab name="Shell" >}}

Quit gofi first.

```bash
gofi source add youtube
gofi source add youtube --cookies-from-browser firefox
gofi source add youtube --google
gofi source add youtube --cookies-from-browser brave --google
```

{{< /tab >}}
{{< /tabs >}}

### Browser Cookies

Sign in to YouTube in the browser first. gofi stores the name of the browser and profile. It does not store the cookies.

Supported browsers:

- Brave, Chrome, Chromium, Edge, Opera, Vivaldi, and Whale
- Firefox, Floorp, LibreWolf, Waterfox, and Zen
- Safari on macOS

gofi also finds the Flatpak and Snap versions of most of them.

gofi uses the browser's last used profile. To use another one, add its name after a colon.

```bash
gofi source add youtube --cookies-from-browser chrome:"Profile 1"
gofi source add youtube --cookies-from-browser zen:Work
```

Firefox and its forks list their profile names at `about:profiles`.

### Google Account

gofi needs an OAuth client that you create once in the [Google Cloud console](https://console.cloud.google.com).

1. Create or choose a project.
2. In **APIs & Services › Library**, enable **YouTube Data API v3**.
3. In **Google Auth Platform › Branding**, set up the consent screen. Choose **External** as the audience.
4. In **Audience**, add your Google account under **Test users**.
5. In **Data Access**, add the scope `.../auth/youtube.readonly`.
6. In **Clients**, create a client of the type **TVs and Limited Input devices**. No other type works.
7. Enter the client ID and secret in gofi when you add the source.
8. Enter the code gofi shows at [google.com/device](https://www.google.com/device).

#### Keeping the Sign-In

Google ends the sign-in after seven days while your app's status is **Testing**.

1. Open **Audience** in the console.
2. Choose **Publish app**.
3. Sign in again. Google shows an "unverified app" warning. You can skip it because the app is yours.

To sign in again, press `enter` on the source's card. You can also quit gofi and use the shell.

```bash
gofi source edit YouTube --sign-in
```

## Changing the Account

Press `e` on the source's card. You can also quit gofi and use the shell.

```bash
gofi source edit YouTube --cookies-from-browser zen
gofi source edit YouTube --no-cookies
gofi source edit YouTube --google
gofi source edit YouTube --no-google
gofi source edit YouTube --forget-google
```

`--no-google` keeps the Google sign-in stored for later. `--forget-google` deletes it.

## Playing Links

`gofi play` takes links to videos, playlists, mixes, and YouTube Music albums.

```bash
gofi play https://youtu.be/dQw4w9WgXcQ
```

## Limits

- A YouTube Music library's albums, artists, and songs cannot be listed. Songs you liked are in **Liked Music**.
- YouTube playlists are read-only in gofi.
- gofi lists the first 1,000 videos of a playlist.
- gofi keeps each playlist for 10 minutes. Press `ctrl+r` to read it again.
- gofi skips private, removed, and blocked videos. They show as `unavailable`.
