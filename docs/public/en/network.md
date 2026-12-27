---
title: Network and proxy
description: Use a proxy or a download mirror when GitHub is slow or out of reach.
group: Help
order: 11
---

Packsmith has to reach GitHub to find and download addons, tukui.org for ElvUI and gitee.com for BigFoot.

## Use a proxy

Open **Settings** in the sidebar and go to **Network**. Under **Proxy**, choose:

| Choice | What it does |
| --- | --- |
| **Follow System** | Uses the proxy set in macOS or Windows. This is the default. |
| **Manual** | Uses the **Proxy address** you enter. |
| **None** | Connects directly. |

A proxy address needs a port, such as `http://127.0.0.1:7890` or `socks5://127.0.0.1:1080`. If a manual proxy does not work, requests fail. Packsmith does not go around it.

**Test Connection** tells whether GitHub can be reached this way. It does not test tukui.org, gitee.com or a download mirror.

## Use a download mirror

If only the downloads are slow, enter the address of a mirror, starting with `https://`, under **Download address prefix**. Packsmith puts it in front of the address of every file it downloads from GitHub.

- Looking for updates of addons still goes to GitHub itself.
- New versions of Packsmith are found and downloaded through the mirror first, and from GitHub if that fails. Their signature is checked.
- ElvUI and BigFoot do not use the mirror.
- Every file is checked against the checksum GitHub lists, so a mirror cannot slip in another file.
