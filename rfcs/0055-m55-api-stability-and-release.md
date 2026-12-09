# RFC 0055: M55 — API stability and release

**Status:** Implemented and released as `v0.1.0`. The [results](#results) were written before the tag, and the [release record](#release) says what happened on it. The policy, the package tiers, the checks, and the release steps are in [the stability and release specification](../specs/stability-m55.md).

## Problem and goal

Goje has no release. Every package is importable, none promises anything, and the module has no version, so `goje new` refuses to run without `-replace DIR` ([G13](../gaps.md)), the scaffold writes the toolchain's own patch version as its `go` line without knowing whether that is too strict ([U8](../gaps.md)), and nobody has seen `goje new` resolve a real tag ([U9](../gaps.md)). [`SECURITY.md`](../SECURITY.md) says that no release is supported. [RFC 0020](0020-m19-release-rehearsal.md) left the go or no-go list and a production channel for later.

A studio that builds on Goje needs three answers before it depends on it: which packages and file formats it may rely on, how a change that would break it is announced, and how it gets a version. The roadmap asks for a stability policy, a list of what is internal, a published release version, a production update channel, and `goje new` without `-replace`, and for G13, U8, and U9 to be closed and a release to pass a go or no-go list.

The goal is a policy that matches what the project can keep, a way to check it that does not rely on memory, a release procedure that has been run as far as it can be without publishing, and the go or no-go list applied honestly to the repository today. Publishing a tag is the maintainer's act; this milestone prepares it and does not do it.

## What exists

- One module, `github.com/krapht-foundation/goje`, with `go 1.27.4`, 64 non-internal packages, 17 packages under `internal/`, and no tag in the form of a version. Tags named `beacon-staging-v…` belong to the staging channel.
- Specifications with a version for each file and wire format: [replay](../specs/replay-v1.md), [match log](../specs/match-log-v1.md), [save](../specs/save-v1.md), [project](../specs/project-v1.md), [level](../specs/level-v4.md), [sprite sheet](../specs/sprite-sheet-v2.md), [font](../specs/font-v1.md), [strings](../specs/strings-v1.md), the [update manifest](../specs/update-m17.md), the [lockstep protocol](../specs/lockstep-m16.md), the [relay](../specs/relay-m18.md), and the [rollback protocol](../specs/rollback-m50.md).
- Pinned hashes for Hero, the skirmish, collision, navigation, and dynamics that turn a change in determinism into a failing test, on this machine and on linux/amd64.
- A release workflow that drafts an unsigned release on a `v*` tag and stages Beacon on a protected environment, and installers and signing scripts that stay off without secrets ([M54](0054-m54-signing-and-installers.md)).
- `goje new`, which reads its own version from the build information, and writes the toolchain's version as the `go` line. Its smoke uses `-replace`.
- This machine's network reaches GitHub and the Go module proxy, and the repository is public. Nothing has been published.

## Decision

**The first release is `v0.1.0`, a preview, and not `v1.0.0`.** A `v1` tag is a promise that nothing in a covered package breaks until `v2`, and Go's tools then refuse to let a `v2` share the import path. The project cannot yet keep it for the whole API: Hero's difficulty has never been played ([U1 to U3](../gaps.md)), the touch layout and the gamepad are untested on devices ([U4, U5](../gaps.md)), the signed release path is untested on a clean machine ([G43](../gaps.md)), and the physics and the rollback session are new. A `v0` version makes no promise to Go's tools, so the policy states its own.

| Tier | Packages | Promise |
| --- | --- | --- |
| **Stable** | The packages that the first games and the tools use for their core job: `engine` and its `fixed`, `grid`, `gmath`, `rng`, `action`, `collide`, `replay`, `save`, `flow`, `effects`, and `lockstep` packages; `audio`, `platform`, `assets`, `diagnostics`, `level`, `locale`, `font`, `sprite`, `tile`, `ui`, `project`, `update`, and `netlink`; and the `goje` command's subcommands and flags | An incompatible change happens only in a minor release, after a release in which the old form was marked deprecated, and the release notes list it. A patch release never changes the API. |
| **Preview** | Packages that are newer or less proven: `engine/dynamics`, `engine/vision`, `engine/steer`, `engine/matchlog`, `engine/rollback`, `engine/desync`, and `netlink/ws`; and the other commands under `cmd/` | May change in any minor release, with notes, and without deprecation. |
| **Not covered** | Everything under `internal/`, the packages under `examples/`, and the library packages under `cmd/`, such as `cmd/relay/relay` | No promise. Copy what you need. |

**File and wire formats are covered with the packages that read them.** A format has a version in its own specification. A change that an older reader cannot read gets a new version, the new reader keeps reading the old one for as long as the tier says, and the pinned hashes of a game are part of that game, not of the engine.

**Determinism is a contract of the Stable packages.** A change to `fixed`, `grid`, `collide`, `rng`, `replay`, or `lockstep` that changes a result for the same inputs is a breaking change, found by the pinned hashes, and is listed in the notes even though no signature changed.

**The minimum Go version is the `go` line of Goje's `go.mod`.** Raising it is a minor release, and `goje new` writes that line, not the version of the toolchain that ran it, so a game does not demand more than Goje does. That answers [U8](../gaps.md).

| Decision | Direction | Consequence |
| --- | --- | --- |
| Check the API, do not trust memory | `make api-check BASE=TAG` compares the exported API of the Stable packages with a tag using `apidiff`, which `tools.mk` pins, and fails on an incompatible change that the commit range does not mark. | The first release has no tag to compare with, so the check is first run after it, and a test of the check runs now against an older commit. |
| Classify every package | A test fails when a package is in none of the three tiers, so a new package has to say which it is. | The list in the specification cannot go stale unnoticed. |
| Releases stay manual | A maintainer pushes the tag. The workflow drafts the release and a new job checks it after publishing. | This milestone does not push, tag, or publish. |
| The production channel is a procedure | A game's studio runs its own channel from a guide, and this milestone does not enable one for Beacon or Hero. | The row of the roadmap is met in part. A channel needs a key, an environment, a URL, and approvers, which only a maintainer can name. |
| A go or no-go list with two bars | A preview release needs the first list. A `v1` release needs both, and the second asks for the real-machine results that [M52](0052-m52-verification-on-real-systems.md) and [M54](0054-m54-signing-and-installers.md) left open. | The list is applied to today's repository in the RFC's results, and it says go for `v0.1.0` or names what blocks it. |

## Plan

1. [`specs/stability-m55.md`](../specs/stability-m55.md): the tiers, the covered surfaces, the deprecation and version rules, the checks, the release steps, the lists, and the production channel.
2. `docs/stability.md` for game authors and `CONTRIBUTING.md` and `SECURITY.md` updates for contributors and reporters.
3. The tier test, `make api-check`, and `goje new` writing Goje's minimum Go version.
4. `scripts/smoke-goje-new-release.sh`, the post-publish check, run here against a local mirror of a temporary tag and recorded as a rehearsal.
5. The go or no-go list in the release runbook, run against the repository, and `docs/update-channel.md`.
6. The record, the registry, and the roadmap.

## Evidence required

- **Policy.** The tier test passes for every package, and fails in a test when a package is added without a tier.
- **API check.** `make api-check` reports no change between two equal trees, reports an incompatible change in a Stable package when a symbol is removed in a scratch copy, reports an addition as compatible, and ignores a Preview change.
- **`goje new`.** A scaffold written by a `goje` built with a version has no `replace`, and its `go` line is Goje's minimum. In a rehearsal with a temporary tag in a local mirror, a scaffold resolves the module, builds for the web, and starts. The same steps against the real proxy are the maintainer's, and they are what closes [G13](../gaps.md) and [U9](../gaps.md).
- **List.** The go or no-go list is run on the current commit, each item with its command or evidence and its answer, and the result for `v0.1.0` is stated.
- **Docs.** The stability guide, the contributor rules, and the security policy agree with the specification. [`make docs-check`](../CONTRIBUTING.md) passes.
- The checks of M1 to M54 pass, and the pinned hashes are unchanged.

## Results

All of this ran on one macOS machine, on the commit that holds this change.

- **Policy.** `docs/stability.md` has a row for each of the packages that `go list` shows, natively and for WebAssembly, since six browser-only editors appear only in the second. The tier test fails for a package in no tier, a package in two tiers, and a row that names no package, and passes on the real table.
- **`goje new`.** It writes the constant minimum Go version, which a test keeps equal to the `go` line of `go.mod`, and with a version it writes no `replace` line. [U8](../gaps.md) is closed.
- **API check.** `make api-check BASE=…` against an earlier commit, 30 commits back, reported compatible additions only. An unchanged tree reported nothing, a removed `update.Cleanup` was incompatible and failed the target, an added symbol in `engine/fixed` was compatible, and a changed `engine/steer.New`, which is Preview, was ignored. It has not run against a published tag.
- **Rehearsal.** In a temporary clone with a temporary tag, reached through a local mirror and `GOPROXY=direct`, `go install` at the tag gave `goje` its version, and the post-publish script ran `goje new` with no `replace`, `go mod tidy`, and a web build, and passed. The real proxy has not been asked.
- **Go or no-go, bar one, on this commit.**

| Item | Answer |
| --- | --- |
| 1. Required checks | `make check` passes here, and `make test-wasm` passes. CI has not run this commit, because nothing is pushed. |
| 2. `linux/amd64` hashes | `make test-linux-amd64` passes. |
| 3. Tiers and API check | The tier test passes. There is no previous tag, so the check against one waits for the first release. |
| 4. Docs | `make docs-check` passes. |
| 5. `goje new` | Passes the tests and the rehearsal with a local mirror. |
| 6. Vulnerabilities | `govulncheck` reports none. |
| 7. Private security reports | Not known to the repository. The maintainer answers it. |
| 8. Registry | The open entries that affect a user are listed in the registry, and the notes name them. [G13](../gaps.md) and [U9](../gaps.md) are planned for the release itself. |
| 9. Unsigned artifacts | The notes will say so. |

  The answer for `v0.1.0` is **go once CI is green on the pushed commit and the maintainer has confirmed item 7**. Bar two is **no-go** today: [G1 to G4, U4 to U6, and G43](../gaps.md) have no real-machine results, no second maintainer has run the list, no preview release has passed the post-publish check, and nobody has played Hero.
- **Production channel.** `docs/update-channel.md` tells a studio how to run its own. No channel is enabled, and the project does not enable one for Beacon or Hero.

## Not checked

- CI on the commit, the real module proxy, a published tag, and a game built outside this repository.
- Whether the tiers are right, and whether `apidiff` against a real tag shows what a studio would care about.
- Bar two, which waits for the work that [M52](0052-m52-verification-on-real-systems.md) and [M54](0054-m54-signing-and-installers.md) left to people with devices.

## Risks and open questions

- **The tiers are a judgment.** A package placed in Stable can turn out to be wrong in its shape, and the policy's answer is a deprecation and a minor release. Placing too few packages in Stable makes the promise cheap and the library awkward to depend on.
- **`apidiff` sees signatures, not meaning.** A changed default, a stricter check, or a new error is not caught. The pinned hashes catch part of it for the deterministic packages.
- **The real proxy is not exercised here.** The module proxy caches a version for good and learns of it only when someone asks for it. A bad `v0.1.0` cannot be removed and is answered with `v0.1.1` and a retraction in `go.mod`. The rehearsal uses a local mirror and says so.
- **Version `v0` and Go's tooling.** A `v0` module has no compatibility promise in Go's eyes. A studio that wants one pins a version, and the policy is the project's own word.
- **Go version policy.** Raising the minimum in a minor release makes studios update their toolchains. The policy limits that to what a feature needs, and it is a risk for studios on a slower cycle.
- **The signed release path is untested.** A `v0.1.0` preview ships unsigned artifacts, as every release so far has, and says so in its notes.

## Out of scope

- Tagging, pushing, publishing, or announcing a release, and enabling a production channel for a game.
- Buying a signing identity, and anything in the gate of [M54](0054-m54-signing-and-installers.md).
- A `v1.0.0`, and splitting the module into several modules.
- A changelog file. The release notes are the changelog.
- Backports, long-term support branches, and a security advisory process beyond [`SECURITY.md`](../SECURITY.md).

## Release

`v0.1.0` is the annotated tag on commit `085e16d`, published as a prerelease with unsigned artifacts for the web, macOS on Apple silicon, Linux on x86-64, and Windows on x86-64. Before the tag, the Check workflow was green on that commit, `make test-linux-amd64` passed, and a dry run of the release workflow passed. Getting the commit green took six commits that fixed failures the hosted runners found for the first time: a Windows path in the install test, the external build of the playground, the crowd smoke's frame count, a stale status text in a browser smoke, and three timing assumptions in the relay's tests and counters.

The release job failed on the tag push, because one `cp` refused the web archives that both runners ship. The tag was not moved. The draft was assembled from the run's artifacts with the job's own commands, the workflow was fixed on `main` in commit `0c67e29`, and that fix has not run on a tag. After publishing, `scripts/smoke-goje-new-release.sh v0.1.0` passed against the real module proxy, so [G13](../gaps.md) and [U9](../gaps.md) are Closed. [G44](../gaps.md) stays Open until a game outside the repository builds on the release.

`v0.1.1` followed on commit `6a4c541`. It is the first release that the fixed workflow drafted itself: the `release` job produced the draft with 11 assets, after the macOS packaging job had been cancelled once with no step run and was rerun on the same tag. The post-publish check passed against the real module proxy. The release carries the documentation fixes of [G46](../gaps.md) and a `README.md` and a `.gitignore` in the `goje new` scaffold, and no engine change.

`v0.1.2` followed on commit `e68a9a8`. It redrew four letters of the built-in font, and the release workflow drafted it by itself. The post-publish check passed against the real module proxy.

`v0.2.0` followed on commit `4c19fe9`, with the minor number because it adds to Stable APIs, adds Preview packages, and changes the cell and the line height of the built-in font. Its first run of the Check workflow, on the commit before, found that the test of the new artifact lines compared forward slashes on Windows, and `4c19fe9` fixed it before the tag. The Check workflow was green on `4c19fe9`, `make vuln` found nothing, `make api-check BASE=v0.1.2` listed only additions, and `make test-linux-amd64` passed. The tag drafted the release with 11 assets, and `shasum -a 256 -c SHA256SUMS` accepted every archive. After publishing it as an unsigned prerelease, `scripts/smoke-goje-new-release.sh v0.2.0` passed against the real module proxy. The notes name the function keys and their replay effect, the new Preview packages, the font cell, the moved `goldenFrames` of Hero, and the relay's log words. [G44](../gaps.md) stays Open.

`v0.3.0` followed on commit `bfecd5d`, with the minor number because it adds to Stable APIs and Preview packages, adds a replay extension block that older readers refuse, and changes the behavior of the Preview package `engine/dynamics`. The first Check run of the commits before it failed twice: a Windows path test that needed a temporary directory, which was fixed before the tag, and the terrace browser smoke on a hosted Linux runner, which passed on the next run of the same code and is registered as G54. The Check workflow was green on `bfecd5d`, `make vuln` found nothing, `make api-check BASE=v0.2.0` listed only additions, and the full local pass of lint, vet, tests, `make test-wasm`, `make test-race`, `make test-linux-amd64`, and every smoke had passed on the tree before the last three commits, which changed only a test and Markdown. The tag drafted the release with 11 assets, and `shasum -a 256 -c SHA256SUMS` accepted every archive. After publishing it as an unsigned prerelease, `scripts/smoke-goje-new-release.sh v0.3.0` passed against the real module proxy. [G44](../gaps.md) stays Open.

`v0.4.0` followed on commit `4e13fcb`, with the minor number because it adds to Stable APIs and Preview packages, adds level version 5, project manifest version 3, two asset kinds, and an action-state trailer that older readers refuse, and gives the Preview package `ui/slots` and `ui.Menu` new fields. It is the first release whose guides were bumped in the release commit before the tag, as the runbook now says, so the module's README at the tag names its own version. The Check workflow on `4e13fcb` first ended with the `smoke` job cancelled after 20 minutes and went green when that job was rerun, which took 18.5 minutes against 13 for the run of `v0.3.0`. `make vuln` found nothing, `make api-check BASE=v0.3.0` listed only additions, and the full local pass of lint, vet, tests, `make test-wasm`, `make test-race`, `make test-linux-amd64`, and every smoke had passed on the same code. The tag drafted the release with 11 assets, and `shasum -a 256 -c SHA256SUMS` accepted every archive. After publishing it as an unsigned prerelease, `scripts/smoke-goje-new-release.sh v0.4.0` passed against the real module proxy. [G44](../gaps.md) stays Open.

`v0.5.0` followed on commit `a958e87`, the release commit that pointed the guides at the new version, with the minor number because it adds to Stable APIs and Preview packages, adds level version 6, a manifest field, an asset kind, and a score waveform that older readers refuse, and gives four structs new fields. The Check workflow was green on `a958e87` in all six jobs, including `windows` and `smoke`, before the tag. `make vuln` found nothing, `make api-check BASE=v0.4.0` listed only additions, and the full local pass of lint, vet, tests, WebAssembly, race, linux/amd64, and every smoke ran on the tree one documentation commit earlier. In that pass the native Hero step of `make smoke-browsers` failed, as in the two passes before it, and passed when run alone; it is registered as [G58](../gaps.md). The tag drafted the release on the second attempt, because the macOS packaging job was cancelled when no runner was assigned and passed when rerun. The draft had 11 assets, and `shasum -a 256 -c SHA256SUMS` accepted every archive. It was published as an unsigned prerelease, `scripts/smoke-goje-new-release.sh v0.5.0` passed against the real module proxy, and `goje`, `verify`, `shot`, and `smoke` installed from the tag. The notes say which choices rest on one or two games. [G44](../gaps.md) stays Open.

`v0.6.0` followed on commit `e4c53a8`, the release commit that pointed the guides at the new version, with the minor number because it adds to Stable and Preview APIs and adds level version 7 and two manifest fields that older readers refuse. The Check workflow was green on `e4c53a8` in all six jobs before the tag, and the earlier full local pass of lint, vet, tests, WebAssembly, race, linux/amd64, and every smoke ran on the tree before the release commit; its first race run failed only because a `GOWORK=off` variable leaked into the shell, and it passed once the variable was unset. `make vuln` found nothing and `make api-check BASE=v0.5.0` listed only additions. The tag drafted the release with 11 assets on the first attempt, and `shasum -a 256 -c SHA256SUMS` accepted every archive. It was published as an unsigned prerelease, `scripts/smoke-goje-new-release.sh v0.6.0` passed against the real module proxy, and `goje`, `verify`, `shot`, and `smoke` installed from the tag. [G44](../gaps.md) stays Open.
