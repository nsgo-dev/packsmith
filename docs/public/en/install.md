---
title: Get Packsmith
description: Build Packsmith from source, the only way to get it until there is a release.
group: Getting started
order: 2
---

There is no release yet, so you build the app yourself. It takes a terminal and a few commands.

## Build it

1. Install [Go](https://go.dev/dl/) 1.27.5 or later, and [Git](https://git-scm.com/downloads).
2. Download the source code:

   ```sh
   git clone https://github.com/nsgo-dev/packsmith.git
   cd packsmith
   ```

3. Build the app for your system:

   ```sh
   go tool nsgo build -target macos_universal   # on Windows: windows_x64
   ```

4. Open the `.dmg` file in `dist/releases` and copy Packsmith to your Applications folder. For Windows, look for the setup program in the same place.

:::caution
The Windows version has never been run on Windows. If you try it, please [report](https://github.com/nsgo-dev/packsmith/issues) how it went.
:::

## Get a newer version

In the same folder, fetch the changes, then build again:

```sh
git pull
```

Next: [install your first pack](first-pack.md).
