# RFC 0053: M53 — Native mobile

**Status:** Proposed. This RFC decides that Goje does not build Android or iOS packages now, and names what would reopen the question.

## Problem and goal

The roadmap left one question open: "Android and iOS packages, if the project decides they are in scope. Today they are out of scope." The test it set was Hero's touch controls. M53 is the point to decide, so that the roadmap neither carries a promise that no one has weighed nor drops one that players need.

The goal is a decision with its reasons, made from what Goje already has on a phone, so that the next person who wants a store listing knows what exists, what it would cost, and what evidence would justify the work.

## What exists

- **The web build on a phone.** [RFC 0018](0018-m17-versus-music-tools-and-reach.md) made the web build an installable, offline-capable web app: a manifest with maskable icons, a service worker that stores the bundle, a viewport that does not zoom, and a canvas that fills the screen. A player adds it to the home screen and starts it full-screen. [The building guide](../docs/building.md#limits) already tells players on phones to use it.
- **Touch input.** The engine reads up to five touches as part of `engine.Input`, and Hero turns them into a stick and a swing and dash button. Chromium's synthetic touches check this in `smoke-input` and `smoke-hero`.
- **The icons.** [The brand guide](../docs/brand/README.md) ships Android and iOS icon sets, and says that they add no runtime target.
- **The hosts.** The desktop host links GLFW with an OpenGL 3.3 core context and an audio library through cgo. The browser host uses WebGL 2 and the page's audio. Neither is a mobile host, and neither of the desktop libraries targets Android or iOS.
- **Evidence from this milestone.** Hero's web build was loaded in Playwright's WebKit engine with an iPhone 13 landscape profile, a 750 × 342 point viewport at a device pixel ratio of 3. It started with no page error, the manifest was linked, and the canvas filled the viewport with letterbox bars at the sides. The title screen was crisp and readable at that size. That run is an emulation. A synthetic tap through `page.touchscreen.tap`, which lifts within one tick, did not start the game, which is the known artifact of [M52](0052-m52-verification-on-real-systems.md), so it says nothing about touch on a phone.
- **The machine of this milestone.** It has no Xcode, no iOS SDK, no Android SDK or NDK, and no phone. Nothing native could be built or run here.

## Decision

**Native Android and iOS packages are not built.** No reference game, gap, or player asks for them, and the one thing the roadmap named as the first test, Hero's touch layout on a real phone, is still unmeasured ([U4](../gaps.md)). The web build already reaches a phone, and the project has not yet shown that it falls short. Building two native hosts first would be work on a guess.

| Question | Answer today | Why a native package would not be better yet |
| --- | --- | --- |
| Can a player get a game on a phone? | Yes, by the installed web app. | A package adds a store listing and a way to charge, which no one has asked for. |
| Does it start offline and full-screen? | Yes, from the service worker and the manifest. | A package is the same on this point. |
| Does it have the engine's determinism? | Yes. The Go code is the same, built for WebAssembly. | A native build would need its own tests on arm64 phones. |
| Does touch feel right? | Unknown. This is [U4](../gaps.md), open. | A native host cannot fix a layout. It would only repeat the question on a different runtime. |

What each option would cost, from the smallest:

| Option | Work | Why not now |
| --- | --- | --- |
| A **web view wrapper**: a thin Android and iOS app that loads the web build from its own files | An Android project, an Xcode project, a signing identity for each store, and a build step in `goje package` | The SDKs, a phone, and store accounts are needed to build, run, and sign it. The game is then still WebAssembly in a web view, with the browser's audio rules and storage limits. Apple's store review treats an app that is only a web page with scrutiny, and this RFC did not check the current text. |
| A **native host** with a Go-to-mobile bridge, using OpenGL ES 3 and a mobile audio API | A new host beside the desktop and browser hosts, because GLFW and the present audio library do not target phones, plus input, lifecycle, suspend and resume, rotation, and safe areas | It is the largest option. It adds a third platform to every shared change, and the project has said that shared behavior is verified on both of its targets. It needs hardware that no maintainer has used for the project. |
| **Documentation** of the web app for phones: how to install, what works, and what is known to differ | A page in the guides, written from a real phone's results | It costs a page and is the useful next step, once [U4](../gaps.md) and [G3](../gaps.md) have real results from the [verification runbook](../runbook/verification.md). |
| A **cross-platform toolkit** that already targets phones | A dependency and a rewrite of the host | It breaks the project's choice of its own small hosts and its reproducible, deterministic builds. |

## What would reopen it

A new milestone, with its own RFC, should open when one of these is true:

1. A real phone, run through the [verification runbook](../runbook/verification.md), shows that the installed web app cannot do something that a game needs, such as audio that will not start, storage that is cleared, or frame times that the web view of a package would not share. The first step is then the web view wrapper, measured against the web app on the same phone.
2. A studio that uses Goje needs a store listing, in-app purchase, or a platform service that a web page cannot reach, and has the accounts and devices to build it.
3. A maintainer with a phone and its SDK offers to carry the work of a host. The first step is then the web view wrapper in a separate repository or directory, so that it does not change the framework's contracts.

## Consequences

- The ROADMAP row for M53 records "not built", and the open decision about mobile is marked decided here. The Mobile row of the capability table keeps "No native Android or iOS distribution".
- No code, format, or guide changes. [The building guide](../docs/building.md#limits) already says that Goje does not generate native Android or iOS projects.
- [U4](../gaps.md) stays the first thing to settle. Its result is the evidence this RFC asks for.
- [M54](../ROADMAP.md) has no mobile packages to sign.

## Out of scope

- Any implementation of the options above.
- Changes to the touch layout or the web app before a phone shows a problem.
- Store policies, accounts, and payments.
- A mobile host of the engine for another game or tool.
