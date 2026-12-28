---
title: Get Packsmith
description: Download Packsmith for macOS or Windows, or build it from source.
group: Getting started
order: 2
---

Open [GitHub Releases](https://github.com/nsgo-dev/packsmith/releases) and find the latest release.

- **macOS** — Open the `-macos-universal.dmg` file and drag Packsmith to Applications. The same file works on Apple silicon and Intel Macs.
- **Windows x64** — Download and run the `-windows-x64-setup.exe` installer. It is unsigned.

## Build it

1. Install [Go](https://go.dev/dl/) 1.27.5 or later, and [Git](https://git-scm.com/downloads).
2. Download the source code:

   ```sh
   git clone https://github.com/nsgo-dev/packsmith.git
   cd packsmith
   ```

3. Build the app for your system:

   ```sh
   go tool nsgo build -target macos_universal -sign -   # on Windows: windows_x64
   ```

4. Open the `.dmg` file in `dist/releases` and copy Packsmith to your Applications folder. For Windows, look for the setup program in the same place.

:::caution
The Windows version has never been run on Windows. If you try it, please [report](https://github.com/nsgo-dev/packsmith/issues) how it went.
:::

## Get a newer version

Packsmith looks for its own new versions once a day and shows what changed. Press **Update**, and it installs the new version and restarts. To look right now, open **Settings** and press **Check for Updates** next to Packsmith. You can also turn the daily check off there.

Versions 0.1.0 and 0.2.0 do not do this yet: download and install the latest release as above. If you built from source, fetch the changes in the same folder, then build again:

```sh
git pull
```

Next: [install your first pack](first-pack.md).
