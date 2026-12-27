---
title: Troubleshooting
description: What to do when an addon is missing, outdated, broken or banned, or does not show up in the game.
group: Help
order: 10
---

## An addon does not show up in the game

| What changed | What the open game needs |
| --- | --- |
| An addon was updated | `/reload` |
| An addon is new | `/reload`, and a restart if it still does not appear |
| An addon was turned off or uninstalled, or a change was undone | A restart |
| The font | A restart |

If that does not help, run the checkup.

## Run the checkup

Open **Settings** in the sidebar, then **Checkup**. It looks for:

| Check | What it finds |
| --- | --- |
| **Banned** | Addons that are [not allowed on Chinese servers](#banned-addons) |
| **Files** | Missing or changed files |
| **Dependencies** | Addons that need another one you do not have |
| **Folders** | Folders in the wrong place or with the wrong name, common after unpacking a zip file by hand |
| **Game version** | Addons that do not say they support this version of the game |
| **Overlaps** | Two addons that do the same job |
| **Settings files** | Leftover or oversized settings files |

Most findings have a button that fixes them.

## An addon is missing or outdated

Packsmith can only offer what authors publish on GitHub, ElvUI on tukui.org and BigFoot on Gitee. Some publish only elsewhere, or not for your version of the game.

- Search for the addon in the library. For many well-known ones, Packsmith gives the reason under Forever and names others to use.
- If the author has a GitHub page, [add the addon yourself](library.md#add-an-addon-that-is-not-in-the-library).
- Otherwise, [open an issue](https://github.com/nsgo-dev/packsmith/issues) with a link to the addon's repository.

If Packsmith does not offer an update you know of, check that the addon is not [locked](updates.md#stay-on-a-version).

## Banned addons

The operator of the Chinese servers does not allow some addons, and having one in the game folder counts even if the game does not load it. This matters only if you play there.

- Packsmith does not install an addon on its list, wherever you play.
- If one is in your game already, the checkup shows it, with the date of the notice or report.
- **Delete for Good…** removes the addon and every copy Packsmith kept. This cannot be undone.

The list is put together from official notices and media reports and cannot be complete. An addon that is not on it is not proven to be allowed.

## Messages

| Packsmith says | What to do |
| --- | --- |
| Quit the game first: it writes over the settings when it closes. | Close the game and try again. |
| The download site is limiting requests. Try again in an hour. | Wait. GitHub and the other sites allow only so many requests from one address. |
| The server cannot be reached. Check the network settings. | See [Network and proxy](network.md). |
| This version is no longer published. | The author replaced the version you locked, and its download is no longer on your computer. **Unlock** the addon to get the newest one. |
| It has no release for this version of the game. | The author has not published a file for it. |
| A download was damaged. Try again. | Try again. The damaged file was not installed. |
| Another addon already uses the same folder. | Uninstall the other addon first. |

For anything else, [open an issue](https://github.com/nsgo-dev/packsmith/issues) and quote the message.
