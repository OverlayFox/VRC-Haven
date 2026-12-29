<h1 align="center">VRC-Haven</h1>

<p align="center">
  <i>Very Reliant Content Haven</i> <br> <b>Bring one live stream to VRChat viewers around the world, on servers you control.</b>
</p>

<p align="center">
  <a href="https://github.com/OverlayFox/VRC-Haven/actions/workflows/go.yml"><img src="https://github.com/OverlayFox/VRC-Haven/actions/workflows/go.yml/badge.svg" alt="Build Status"></a>
  <a href="https://github.com/OverlayFox/VRC-Haven/actions/workflows/codeql.yml"><img src="https://github.com/OverlayFox/VRC-Haven/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <a href="https://github.com/OverlayFox/VRC-Haven/actions/workflows/e2e.yml"><img src="https://github.com/OverlayFox/VRC-Haven/actions/workflows/e2e.yml/badge.svg?branch=main" alt="e2e Player Tests"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/OverlayFox/VRC-Haven" alt="Go Version">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/OverlayFox/VRC-Haven" alt="License"></a>
</p>

<p align="center">
  <img src="images/VRC-Haven-WorldMap-Example.png" alt="Map showing a Frankfurt flagship server sending the stream over SRT to escorts in Vancouver, New York, Frankfurt, Cape Town and Sydney" width="1200">
</p>

## What is VRC-Haven?

VRC-Haven is a self-hosted, multi-server streaming network for VRChat. <br>
You run servers in the regions you choose, and VRC-Haven spreads viewers across them, so each viewer watches from a server close to them. <br>
It fills the same role as [VRCDN](https://vrcdn.live/), but runs entirely on infrastructure you own.

Everyone uses the **same link** in [VRChat](https://hello.vrchat.com/). <br>
VRC-Haven works out where each viewer is and sends them to the right server, so nobody has to pick one.

> _The escorts and flagship are run on servers you own, this project does not provide the infrastructure just the software._ <br>
> ⚠️ **Early Development Notice**: This project is in the alpha stage. Expect bugs and missing features.

> [!NOTE]
> **VRC-Haven is not affiliated with [VRCDN](https://vrcdn.live/) nor with [VRChat](https://hello.vrchat.com/).<br>
> It's an independent project.**

## Is it right for me?

| Do you want to...                                               | Good fit?  |
| --------------------------------------------------------------- | :--------: |
| Stream to VRChat viewers in different countries?                |   ✅ Yes   |
| Run the servers yourself?                                       |   ✅ Yes   |
| Use open-source software with no ads, tracking or enforcements? |   ✅ Yes   |
| Have something that works out of the box?                       | 🚫 Not yet |

**Sounds like a fit?** <br>
Follow the [Getting Started guide](docs/getting-started.md) to set up your own servers. <br>
_We are currently still working on a standalone windows build._

## Features

| Feature                          | What it means for you                                                       |
| -------------------------------- | --------------------------------------------------------------------------- |
| **Same link for everyone**       | Viewers are sent to the closest server automatically                        |
| **Your quality stays untouched** | Your video is passed along exactly as you sent it and never re-encoded      |
| **Survives short drop-outs**     | If your stream disconnects, players wait 30 seconds for you to come back    |
| **Web dashboard**                | See your stream, servers and viewers in one place, or read the data as JSON |
| **Lightweight**                  | One small program per server that uses very little RAM and CPU              |
| **Self-hosted**                  | You keep full control over your streaming servers                           |

## Supported Players:

This section shows the current status of support for different players and player engines that are used in VRChat. <br>
[VRChat Player Documentation](https://creators.vrchat.com/worlds/udon/video-players/)

✅ Fully supported | 🟡 Partially Supported | 🚫 Not supported | ❔ Not yet tested but should work

### Video Playback Engines:

| Status | Engine                                                            | Notes                                                                                                                                                                                                                                                                                                                  |
| :----: | ----------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
|   ✅   | [AV-Pro](https://www.renderheads.com/content/docs/AVProVideo-v3/) | [![e2e Player Tests](https://github.com/OverlayFox/VRC-Haven/actions/workflows/e2e.yml/badge.svg?branch=main)](https://github.com/OverlayFox/VRC-Haven/actions/workflows/e2e.yml) <br> Uses Windows Media Foundation for playback on Windows. The e2e tests check HLS compliance and playback through Media Foundation |
|   🚫   | Unity Video Player                                                | Not officially supported for [livestreams by VRChat](https://creators.vrchat.com/worlds/udon/video-players/#choosing-avpro-or-unity-video-player)                                                                                                                                                                      |

### Video Players:

All player tests were done with VRChat OnPC on Windows11

| Status | Player                                                                       | Notes                                                                                                                                                                                                                           |
| :----: | ---------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
|   ✅   | [VideoTXL](https://github.com/vrctxl/VideoTXL)                               | Tested with redirection in [Stage Flight](https://vrchat.com/home/world/wrld_4957c74a-9dc3-411e-9837-93bb737b377a/info) from [Micca](https://vrchat.com/home/user/usr_3c53e8f0-9319-4cd0-927b-5ab18c3b1316) (2026-12-29)        |
|   ✅   | [USharpVideo](https://github.com/MerlinVR/USharpVideo)                       | Tested with redirection in [Zixha's Apartment](https://vrchat.com/home/world/wrld_383c3fd1-ef79-489f-a971-a025b53aadf3/info) from [Zixha](https://vrchat.com/home/user/usr_0bfb5c2c-5afd-4ff1-bd70-67417dfdb3b9) (2026-12-29)   |
|   ✅   | [VizVid](https://github.com/JLChnToZ/VVMW)                                   | Tested with redirection in [VizVid Demo World](https://vrchat.com/home/world/wrld_7239d09c-7b25-43a5-8ccd-502d986b016a/info) from [Vistanz](https://vrchat.com/home/user/usr_d77ac44d-385b-4cb6-aa4c-8fd637ea30d4) (2026-12-29) |
|   🟡   | [ProTV](https://gitlab.com/techanon/protv)                                   | Issue with a resync that can happen every 10 minutes which gets viewers stuck until they manually resync, tracked in [Ticket-#21](https://gitlab.com/techanon/protv/-/work_items/21)                                            |
|   ❔   | [RiskiPlayer](https://github.com/RiskiVR/RiskiPlayer?utm_source=chatgpt.com) |                                                                                                                                                                                                                                 |
|   ❔   | [YamaPlayer](https://github.com/koorimizuw/YamaPlayer)                       |                                                                                                                                                                                                                                 |

## Deploying Escorts to Linode

Ansible playbooks can create one escort per Linode region for a flagship you already run. See the [Linode deployment guide](docs/ansible.md).

## Development

Logging, live state and profiling are covered in the [development guide](docs/development.md).

## Roadmap

- [x] Proof of Concept
- [x] Code refactoring for improved readability and maintainability
- [x] Better circular buffering
- [x] MPEG-TS Demuxing
- [x] ~~RTSP Muxing~~
- [x] Move from RTSP to HLS due to VRC not implementing RTSP return codes
- [x] Web interface for monitoring
- [x] Configurable passphrase and stream ID
- [ ] [#128](https://github.com/OverlayFox/VRC-Haven/issues/128) - Add UPnP for easier usability by normal users
- [ ] [#77](https://github.com/OverlayFox/VRC-Haven/issues/77) - Allow only a certain amount of viewers per node
- [ ] [#74](https://github.com/OverlayFox/VRC-Haven/issues/74) - Add Windows frontend
- [ ] [#129](https://github.com/OverlayFox/VRC-Haven/issues/129) - Syncing between SRT-Servers and HLS clients
- [ ] [#130](https://github.com/OverlayFox/VRC-Haven/issues/130) - Pirate Mode - allows server to only broadcast the HLS signal on LAN
- [ ] [#131](https://github.com/OverlayFox/VRC-Haven/issues/131) - SRT chaining - allows nodes to pull SRT streams from other nodes
- [ ] [#132](https://github.com/OverlayFox/VRC-Haven/issues/132) - Allow any escort to be promoted to a flagship if no flagship exists yet
- [ ] [#133](https://github.com/OverlayFox/VRC-Haven/issues/133) - When an escort disconnects, its viewers should be redirected to a different escort instead of dropped
- [ ] [#75](https://github.com/OverlayFox/VRC-Haven/issues/75) - Tell the publisher when the codec or keyframe interval is not supported
- [ ] [#78](https://github.com/OverlayFox/VRC-Haven/issues/78) - Use FEC on the SRT links between flagship and escorts

## AI Disclosure

**In this project, people make the decisions and machines don't.**

> "A computer can never be held accountable, therefore a computer must never make a management decision." (IBM, 1979)

VRC-Haven is developed with help from Claude (Anthropic). Claude is used as a tool, never as a decision maker. AI may suggest improvements and refactors to existing code, help with debugging and write documentation. It may also write tests in full, because unit and e2e tests lock in behaviour that a human has already decided on. AI does not choose the tech stack, add dependencies or rewrite large parts of the code. People make those decisions.

- **You own what you push.** It doesn't matter who or what wrote the code, but whoever submits it must understand it and answer for it. "The AI wrote it" is not an excuse.
- **No AI signatures in commits or PRs.** Commits carry only the name of the person who made them. CI rejects AI `Co-Authored-By` trailers and "Generated with" lines.
- **Every bug gets an issue,** and the PR that fixes it links to that issue (`Fixes #123`).
- **Keep it simple, stupid.** Changes stay as small and simple as possible.

Changes are checked with Go unit tests, e2e tests, manual testing, static analysis, linting and CI. The repository also has a Claude Code setup in [`CLAUDE.md`](CLAUDE.md) and [`.claude`](.claude) that follows these rules:

- A Go reviewer and a video streaming reviewer check changes before they are committed. They report findings for a person to act on.
- A bug-ticket agent opens an issue when a person decides that a bug needs one.

VRC-Haven does not use AI models, AI APIs or external AI services at runtime.

You can read the full policy in the [AI Disclosure document](docs/ai_disclosure.md).

## License

VRC-Haven is free software under the [MIT License](LICENSE). It is provided as is, without warranty of any kind.
Nothing in this README or the license limits liability that cannot be limited under applicable law.

VRC-Haven is built on open-source Go libraries listed in [`go.mod`](go.mod). Each one is covered by its own license.

## Acknowledgments

### GeoLite data

This product includes GeoLite Data created by MaxMind, available from [https://www.maxmind.com](https://www.maxmind.com).

VRC-Haven does not ship the GeoLite database. Each server downloads it with the MaxMind account you configure, so you accept the [GeoLite End User License Agreement](https://www.maxmind.com/en/geolite2/eula) yourself and have to follow its terms.

### Trademarks and affiliation

VRC-Haven is an independent project. It is not affiliated with, endorsed by or sponsored by VRChat Inc., [VRCDN](https://vrcdn.live/) or MaxMind, Inc. and it does not represent their views.

VRChat is a trademark of VRChat Inc. MaxMind and GeoLite are trademarks of MaxMind, Inc. Other names belong to their respective owners.
These names are used only to describe what VRC-Haven works with or how it compares.

VRC-Haven does not need VRChat. Any game, platform or player that can play an HLS stream can use it.

### Data protection

Your servers process viewers' IP addresses. They use them to look up an approximate location, show them in the logs (`client_ip`) and use them to tell viewers apart.
Under the EU General Data Protection Regulation (GDPR), IP addresses can be personal data. Whoever runs the servers is the controller for this processing, not the authors of VRC-Haven.

The location lookup runs locally against the downloaded database. VRC-Haven does not send viewer data to its authors or to MaxMind.
If your viewers are in the EU or EEA, decide how long to keep logs and tell viewers how their data is used, for example in your event or world description.
