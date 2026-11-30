# RFC 0020: M19 — Release rehearsal for desktop and web

**Status:** Closed early for the pre-alpha. The rehearsal fixed the defects it found on macOS and the web, and staged Beacon `0.0.1-m19.1`. The remaining checks and the go or no-go list are deferred to the first stable release; see [Deferred](#deferred).

## Problem and goal

[M18](0019-m18-live-matches-and-distribution.md) proved the packaging, signing, and update path with Beacon, but it did so on hosted CI runners, a local web server, and a staging channel that only the maintainers use. The [building guide](../docs/building.md#limits) already records two gaps: Windows x64 was verified with Mesa software OpenGL rather than on a physical machine, and no one other than the maintainers has followed the documented workflow. Nothing yet shows that a downloaded Beacon starts on a player's computer, that an installed web build picks up a new version, or that the release procedure can be repeated by someone who did not write it.

M19 rehearses a public preview of Beacon for native desktop and web without publishing one. Its outcome is evidence: a written release procedure that was followed end to end, a record of what happened on real machines, and a go or no-go list for the first production channel.

## Decisions for review

| Decision | Recommendation | Alternative and tradeoff |
| --- | --- | --- |
| Scope | Add no engine or gameplay features. Fix only what the rehearsal exposes in packaging, updates, the service worker, and the documentation. | Combine the rehearsal with new features. A failure would be harder to attribute, and the milestone would no longer end in a release decision. |
| Real machines | Check unsigned CI artifacts on physical macOS, Windows x64, and Linux with a hardware OpenGL driver first, because they leave nothing permanent behind. Stage a signed version only after they pass, then repeat the checks on the browser download. Record the operating system, GPU, and result for each. | Stage first. A published tag and immutable release can never be reused, so every failed attempt would consume a version. Rely on hosted runners alone. They cannot show driver, window-system, or first-run behavior, which is what a player meets first. |
| Web hosting | Serve a staged web build from a real HTTPS origin and verify install, offline launch, and the switch to a newer version for a returning visitor. | Keep verifying against a local server. It cannot show how an origin, its cache headers, and an existing service worker cache interact. |
| Independent trial | Ask someone who did not write Goje to build, package, and update a small game from a fresh checkout, using only the documentation. Treat every question they ask as a documentation defect. | Run the steps again ourselves. We already know the undocumented parts, so the check would pass. |
| Code signing | Do not add Authenticode or macOS notarization in M19. Measure the first-run prompts on real machines and decide with that evidence. Purchasing a signing identity needs separate maintainer authorization. | Add signing now. It requires paid identities, secret handling, and a new protected workflow before there is evidence that the prompts block anyone. |
| Production channel | Write the enabling procedure and the go or no-go list. Leave the production channel disabled. | Enable it at the end of the rehearsal. Publishing needs a separate maintainer decision, as in M18. |

## Proposed design

### Real-machine smoke

The release workflow's build job already produces Beacon archives for each desktop system and the web build, without signing or publishing anything. First download those CI artifacts, launch them on each system, and play a round. The shipped archives do not contain Beacon's smoke host, which is behind build tags, so a person plays a round by hand with the keyboard, and in the browser by touch, to check win, timeout, and restart. A checkout of the commit can also run the native smoke on the same machine. When the artifacts pass, stage a version through the protected workflow, check the published archive against the signed manifest with `goje update`, and repeat the checks on the file a browser downloads from the release page. Record how the system reacted to an unsigned program, including the macOS **Open Anyway** step and Windows SmartScreen, so that the signing decision has data. These checks are manual because the hosted runners lack the hardware, and the rehearsal records their results in the procedure rather than adding unattended jobs.

### Web update behavior

Publish the web package behind HTTPS on a staging path that is not linked from the project README. Verify that the first visit installs the service worker, that a repeat visit works with the network off, and that publishing a newer version reaches a returning visitor without clearing site data.

The version change itself is checked locally by the Beacon build smoke, which publishes a second bundle at the same origin. The [service worker](../specs/build-m15.md) does not take over open pages, so a controlled page keeps its version, even across a reload, until every tab or window has closed, and the next page then receives the new version. That is intentional, because replacing the cache under a running game could mix two builds. The [building guide](../docs/building.md) now says that reloading is not enough. The hosted check confirms that a real origin and its cache headers do not change this behavior; it does not need a fix unless it does.

### Release procedure

Write a human-facing [runbook](../runbook/release.md) that covers choosing a version, staging, verifying on real machines, checking the web update, deciding go or no-go, and rolling back by publishing a newer fixed version, since a signed channel never accepts an older one. It links to the specifications for the rules and states which steps require maintainer authorization. The independent trial starts from the runbook and the guides, not from a conversation with the authors.

### Evidence record

Record results in this RFC's verification section in the same form as M18: the machine, the operating system and version, the graphics hardware, the archive digest checked, and the outcome. Do not claim a platform that has no entry. Where a machine is unavailable, state that the platform remains verified only on the hosted runner.

## Delivery and acceptance

| Slice | Exit check |
| --- | --- |
| Native machines | On physical macOS, Windows x64, and Linux, the CI artifact launches and completes Beacon's win, timeout, and restart paths. The staged archive then passes `goje update` verification, launches from a browser download, completes the same paths, and exits cleanly. The first-run prompts and workarounds are recorded for each system. |
| Web origin | On a real HTTPS origin, the web build installs, launches with the network off, and a returning visitor receives a newer published version. The staged path is removed after the check. |
| Independent trial | A person outside the project builds and packages a small game, signs a manifest, and verifies an update using only the documentation. Every blocking question becomes a documentation change or a defect. |
| Procedure | A maintainer follows the runbook to stage a new Beacon version without help from its author, and publishes the go or no-go list. |
| Regression | `make check`, the race tests, and `make smoke-goje-build` still pass, and the hosted CI jobs pass on the commit. |

### Verification to date

| Source | System | Hardware | Archive digest | First-run prompts | Result |
| --- | --- | --- | --- | --- | --- |
| CI artifact, [run 45863820117](https://github.com/krapht-foundation/goje/actions/runs/45863820117), commit `b00a86f` | macOS 15.5, arm64, MacBook | Apple M4 Pro, built-in speakers | `sha256:bd9aaa115ab2887a6f99c87e0ed2b8190fb5fae62f9b8400065257e805e7c453` | None. The archive was downloaded with `gh` and extracted with `tar`, so it carried no download mark; the Gatekeeper path is not yet checked. | Launched, played, and exited with status 0. Audio was clean. |
| Staged release `0.0.1-m19.1`, [run 46464235139](https://github.com/krapht-foundation/goje/actions/runs/46464235139), commit `0ac7f34fb1` | macOS, arm64, MacBook | Apple M4 Pro | `sha256:a1cadea845851d009e953772c4e9d9588ea642a226b5a727303a0223e6951b24` | `gh` download: none, since it carried no download mark. Browser download of the same asset, through Mister Download Manager: the archive and the extracted app both carried `com.apple.quarantine`, Gatekeeper blocked the first launch, and **Open Anyway** appeared in Privacy & Security. The dialog text was not recorded. | `goje update` verified and downloaded the `gh` copy, and its digest matched a plain download. `codesign --verify --strict` passes and the minimum macOS is 13.0. The browser download had the same digest, and the extracted app passes `codesign --verify --strict` while `spctl` reports it rejected. Its quarantine flags changed from `0081` on the archive to `00c1` on the app, which agrees with the user approving it. After Open Anyway the app launched and a round was won. Timeout, restart, audio, and exit status were not recorded. |

The rehearsal found two defects that the hosted runners could not show, and both are fixed on `main`:

- **Deployment target.** The first macOS artifact was built on a macOS 26 runner, and its executable required macOS 26.0 although `Info.plist` promised 12.0. macOS 15.5 refused to open it with "You can't use this version of the application with this version of macOS." The desktop build now sets the deployment target to the same version, and the Beacon build smoke compares the two. See the [build specification](../specs/build-m15.md).
- **Audio period.** miniaudio's default 10 ms device period crackled on the built-in speakers although every callback arrived on time and took under 150 µs. A 40 ms period played cleanly. See the [mixer specification](../specs/audio-mixer-m15.md#hosts).

### Web origin

The web build ran on a real HTTPS origin: GitHub Pages at `https://krapht-foundation.github.io/goje/beacon-check/`, served from a temporary `web-check` branch with Pages enabled for the check. The page was an unlinked sub-path, so the service worker scope was `/goje/beacon-check/` rather than the origin root. Headless Chromium used a fresh profile and the CI web archive from candidate 3, whose SHA-256 is `7fb09089204bb1a6…`. The older bundle was the CI archive. The newer bundle was a local build of the same game under another name, standing in for a later release. The check passed:

- The first visit installed the worker with the expected scope and one cache named for the bundle hash. The host's `Cache-Control` was `max-age=600` for the page and the WebAssembly file.
- A repeat visit was controlled and drew the game. Chromium reported no installability errors.
- With the network off, a reload started from the service worker and drew the game.
- After the newer bundle was published, it was live on the host in 23 seconds. `registration.update()` installed the new worker, which waited. A reload still showed the old version. After every page closed, the next visit showed the new version and only the new cache remained.

This agrees with the local smoke, and the host's cache headers did not change the behavior. The check covered Chromium on macOS only. Safari, Firefox, a touch device, and an installed-app window were not checked. Pages was disabled and the temporary branch deleted afterwards; the site returns 404.

### Independent trial and runbook dry run

A reader who used only the public documentation built, packaged, signed, and verified an update for a new game on macOS arm64 and web. Every step completed, but three gaps would have stopped an outsider: how to require an unpublished Goje, the `goje manifest` and `goje update` flags, and how to try `goje update` locally, since it accepts only HTTPS. A maintainer who had not written the runbook followed it, and found missing prerequisites, an unverifiable "required checks" precondition, and no Gatekeeper procedure. The [building guide](../docs/building.md) and the [release runbook](../runbook/release.md) now answer each.

The dry run also found that the macOS bundle's code signature was invalid: the linker signed the bare executable and the packager wrapped it afterwards. `codesign --verify --strict`, `spctl`, and `syspolicy_check` reported a fatal error. `goje build` now signs the whole bundle ad hoc, and the Beacon build smoke passes with identical packages from two runs. The same pass found that the promised minimum of macOS 12 was wrong: Go 1.27 requires macOS 13, and its linker warned about it on every build. The deployment target and `LSMinimumSystemVersion` are now `13.0`. On the staged build, a launch of a quarantined browser download was blocked with **Open Anyway** available, so players get the documented prompt rather than a damaged-app error.

### Deferred

The project is pre-alpha and has no players yet, so the rest of the rehearsal would cost more than it would show. These checks move to the first stable release, and the evidence recorded above stays valid for them:

- Windows x64 and Linux on physical hardware, with the first-run prompts for each. Until then they are verified only on hosted runners.
- The play checklist on the staged build for timeout, restart, audio, and exit status, and a hand-played check of the staged web ZIPs.
- Safari, Firefox, a touch device, and an installed-app window for the web build.
- A maintainer other than the author following the [release runbook](../runbook/release.md), and the go or no-go list for a production channel.

The staging channel stays at `0.0.1-m19.1`. A published tag and immutable release cannot be retracted, and a pre-alpha channel that nobody uses does no harm.

## Out of scope

Native Android and iOS distributions, Authenticode, macOS notarization, installers, automatic installation of a verified update, key rotation, a production channel, new gameplay, and new engine features. Signing can enter a later milestone if the recorded first-run behavior shows that players cannot reasonably get past it.

## Next milestone

M20 gives the engine its first directly controlled action game. See [RFC 0021](0021-m20-action-hero.md).
