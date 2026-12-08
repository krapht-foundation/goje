# Verify and stage a Beacon preview release

## When to use

Use this procedure to check a Beacon build on real machines and then, only if it passes, publish it on the staging channel. It covers native desktop builds for macOS, Linux, and Windows, and the web build. It does not cover native Android or iOS, code signing, or the production channel. See [RFC 0020](../rfcs/0020-m19-release-rehearsal.md) for the reasons.

The [verification runbook](verification.md) has the procedures for the individual systems, browsers, and devices that the checks below use, and the release gate.

The procedure has two stages. The first uses unsigned continuous-integration artifacts, which leave nothing permanent behind, to find problems cheaply. The second signs and publishes an immutable prerelease, and only then checks the update path and the first-run behavior a player sees. Stage a version only after the first stage passes, because a published tag and release can never be reused.

You need:

- Maintainer permission on `krapht-foundation/goje` to run the [release workflow](../.github/workflows/release.yml). For staging, you also need permission to push tags and a maintainer who is a required reviewer of the `beacon-staging` environment. The reviewer approves the signing job; the person who starts the run can be the same person.
- The Go toolchain named in `go.mod` and the GitHub CLI, signed in, on the machine where you run the commands below.
- For the real-machine checks, one physical macOS, one Windows x64, and one Linux machine with a hardware OpenGL driver, and a browser on each.
- For the web check, an HTTPS origin and path you control that is not linked from the project README.

Running the build workflow only builds and uploads artifacts. Publishing a tag or release, uploading to a host, and any change to secrets, variables, or environments require explicit maintainer authorization. Do not continue past a step marked **Authorization** without it. This runbook never enables a production channel.

Set these once. The public key is the half the maintainers configured as the `BEACON_STAGING_PUB` repository variable; a client must obtain it independently of the files it verifies.

```sh
REPO=krapht-foundation/goje
CHANNEL=https://raw.githubusercontent.com/$REPO/refs/heads/beacon-staging-channel/update.json
ARTIFACTS="https://github.com/$REPO/releases/download/beacon-staging-v{version}/{file}"
```

## Procedure

### 1. Build the candidate

1. Start from the commit you intend to ship, on `main`, with its `Check` run green. `main` has no required status checks, and a quick follow-up push cancels the run of the previous commit, so confirm it yourself and re-run a cancelled one:

   ```sh
   gh run list --workflow check.yml --repo "$REPO" --commit COMMIT
   ```
2. Run the build and nothing else. With no inputs the workflow builds on all three desktop systems and does not sign, tag, or publish.

   ```sh
   gh workflow run release.yml --repo "$REPO" --ref main   # in a terminal, press Enter to leave both inputs empty
   gh run list --workflow release.yml --repo "$REPO" --limit 1   # note the run ID of the run you just started
   gh run watch RUN_ID --repo "$REPO" --exit-status
   ```

3. Download the artifacts. Each one holds that system's archives for the playground and Beacon, named `goje-beacon-0.0.0-dev-PLATFORM.tar.gz` (`.zip` on Windows). The web ZIP comes from the Ubuntu artifact; the Windows job does not upload one. GitHub keeps artifacts for 90 days by default.

   ```sh
   gh run download RUN_ID --repo "$REPO" --dir candidate
   ls candidate/*/goje-beacon-*
   ```

   Record the commit and run ID, and the SHA-256 digest of each archive straight after the download: candidates upload no `SHA256SUMS`, so nothing else can check a digest later. A development build is not signed, so its version is not a version of the channel. An artifact downloaded from the run's web page is a ZIP that wraps the archive.

### 2. Verify the candidate on each native system

Repeat on each machine. The platform names are `darwin-arm64`, `linux-amd64`, and `windows-amd64`; copy the Beacon archive for that system to the machine, or run the download there.

1. Extract the archive and start the game. Record whether it opens, and any operating system prompt. A copy that `gh` downloaded has no download mark, so this shows launch behavior, not the first-run prompts. To see those early, download the same artifact from the run's web page in a browser and extract it with the system's default extractor. On macOS, record which browser you used, because some extract archives themselves, and make a fresh download for every attempt, because **Open Anyway** and `xattr -d` clear the mark for good. Before you launch, check that the mark is present with `xattr -p com.apple.quarantine` on the archive and on the extracted `.app`; without it the test shows nothing. Then run `codesign --verify --strict -vv` and `spctl --assess -vv` on the app and record their output (`spctl` is expected to say `rejected`, because the app is not notarized, and `codesign` must say `valid on disk`). Double-click the app in Finder and record the exact dialog text. The choice is in **System Settings → Privacy & Security → Open Anyway**, and it appears only for a short time after the blocked attempt. Since macOS 15, Control-click → Open no longer bypasses the prompt.
2. Play Beacon by hand with the [play checklist](#play-checklist).
3. Record the machine, operating system and version, graphics hardware and driver, the archive's SHA-256 digest, and the outcome.

To run the automated native checks on the same machine, use a checkout of the commit with the Go toolchain, Node, and Playwright, as `make smoke-goje-build` does. The shipped archives are built without Beacon's smoke host, which is behind build tags, so they cannot run it. The scripts are Bash; on Windows, run them from Git Bash. This has been run on macOS and on hosted runners only.

#### Play checklist

Confirm each of these, which the [Beacon specification](../specs/beacon-m18.md#rules) defines:

- The window title starts with `Goje Beacon`, and three blue beacons appear on the board.
- A click or tap lights a beacon. Arrow keys or **WASD** move the tomato, and **Space** lights the beacons above it.
- Lighting all three beacons shows `ALL LIT! TAP OR R`. Starting a round and then lighting nothing for 10 seconds shows `TIME UP! TAP OR R`.
- **R**, **Enter**, **Space**, or a click restarts after the result, and the beacons are unlit again.
- Music plays, quiets after a win or timeout, and returns on restart. Sound effects play.
- Closing the window ends the process without an error message. Run it once from a terminal; the exit status should be 0.

### 3. Verify the candidate's web build

**Authorization:** ask the maintainer before uploading to any host.

1. Extract `goje-beacon-0.0.0-dev-web.zip` from the Ubuntu artifact and upload the files to the staging path of your HTTPS origin.
2. In a fresh browser profile, open the page. Check that the game loads and plays by keyboard, and by touch on a touch device, following the play checklist. Check that the browser offers to install the app.
3. Close and reopen the page with the browser's network disabled. The game must start from the cache.
4. For the update check, first upload an older bundle, such as the previous staged version's web ZIP, visit the page once, and reload it once so that the service worker controls the page. Then upload this candidate's files over it. Visit again; the old version should keep running, even after a reload. Close every tab and window of the page, open it again, and confirm that the new version is served. A reload alone is not enough; this is documented in the [building guide](../docs/building.md#what-you-get).
5. Record the browser, version, operating system, origin, and result. Remove the staged path when you finish.

### 4. Decide whether to stage

Stage only if the candidate launched and completed the play checklist on all three systems and in the web build, and no failure is unexplained. Fix problems on `main` and build a new candidate instead of staging a known defect; staging is permanent.

### 5. Stage the version

**Authorization:** ask the maintainer to approve staging this version.

1. Find the version on the channel now, and choose a [semantic version](https://semver.org/) that is strictly newer. A signed channel never accepts an equal or older version. Versions in the `0.x.y` range are appropriate until the project has a stable release. Record the version you are replacing as `PREVIOUS`.

   ```sh
   gh variable get BEACON_STAGING_PUB --repo "$REPO" > beacon-staging.pub
   go build -o goje ./cmd/goje
   ./goje update -manifest "$CHANNEL" -key beacon-staging.pub -name goje-beacon -current 0.0.0
   ```

2. Tag the commit you verified and start the run. Pushing the tag does not start anything by itself.

   ```sh
   VERSION=0.1.0   # no leading v; the version must be higher than the channel's
   PREVIOUS=0.0.1-m18.2   # the version that `goje update` printed in step 5.1
   git tag "beacon-staging-v$VERSION" COMMIT
   git push origin "beacon-staging-v$VERSION"
   gh workflow run release.yml --repo "$REPO" --ref "beacon-staging-v$VERSION" \
     -f stage_version="$VERSION" -f previous_version="$PREVIOUS"
   ```

3. The `package` jobs build again on all three desktop systems. The `stage` job then waits for a `beacon-staging` reviewer. The reviewer confirms that the run was started on the expected tag, that `git rev-parse "beacon-staging-v$VERSION^{commit}"` is the commit verified in step 1, and that `previous_version` is the version the channel serves now, and then approves it in the Actions UI. If anything is wrong, choose **Reject** there or run `gh run cancel RUN_ID --repo "$REPO"`. Only this job can use the signing key, the `BEACON_STAGING_KEY` secret of the `beacon-staging` environment, which accepts only tags that match `beacon-staging-v*`. The environment also needs the `BEACON_STAGING_PUB` variable, and the repository needs GitHub's immutable releases setting.

   Approval moves the channel to the new version before step 6 has run on any machine. If a first-run check then fails, the only repair is a newer version; see [Recovery](#recovery-and-escalation).
4. Wait for `package`, `stage`, and `verify-stage` to pass. `verify-stage` is the [staging smoke](../specs/update-m18.md#verification) over real HTTPS. It checks the new version, `PREVIOUS`, rollback refusal, a wrong key, and the web ZIP served in place of the native archive. It runs for `linux-amd64` only, so macOS and Windows are covered by step 6.

If the run fails before the prerelease exists, read the failure, and delete the tag with `git push origin :"refs/tags/beacon-staging-v$VERSION"` and `git tag -d "beacon-staging-v$VERSION"` only if `gh release view "beacon-staging-v$VERSION" --repo "$REPO"` reports that no release exists. A draft left by a failed run counts as a release. If a release exists, never reuse the version; go to [Recovery](#recovery-and-escalation).

### 6. Verify the staged release

Repeat on each machine, using the platform names above. Windows archives are `.zip`; the others are `.tar.gz`. Build `goje` there with the Go toolchain, or copy a binary you built for that system.

1. Download the archive the way a player would, with a browser, from the release page `https://github.com/krapht-foundation/goje/releases/tag/beacon-staging-v$VERSION`. This gives the file the download mark that triggers the operating system's first-run checks.
2. Download and verify the same archive with the updater, then compare digests. The updater accepts the file only if the signed size and SHA-256 digest match.

   ```sh
   FILE=goje-beacon-$VERSION-PLATFORM.tar.gz
   mkdir verified
   ./goje update -manifest "$CHANNEL" -key beacon-staging.pub -name goje-beacon \
     -current 0.0.0 -artifacts "$ARTIFACTS" -file "$FILE" -o verified
   shasum -a 256 verified/"$FILE" path/to/browser-download/"$FILE"
   ```

   Use `sha256sum` where `shasum` is missing and `Get-FileHash` in PowerShell. The two digests must be identical.
3. Extract the browser-downloaded archive with the system's default extractor, so that the download mark carries over, and start the game as a player would, from Finder, Explorer, or the file manager. Record what the system did on the first launch. On macOS, a `.app` that is ad-hoc signed but not notarized stops at Gatekeeper until the player chooses **Open Anyway**; if the dialog says the app is damaged instead, treat it as a defect. On Windows, SmartScreen may warn about an unsigned executable. Record each prompt and the exact steps that got past it, or that it could not be passed.
4. Run the [play checklist](#play-checklist) again on the staged build.
5. Record the machine, operating system and version, graphics hardware and driver, the archive digest, each first-run prompt, and the outcome.

For the web build, take `goje-beacon-$VERSION-web.zip` from the verified download, so that it is the signed file (run the command in step 2 again with `-file goje-beacon-$VERSION-web.zip`), and repeat the web checks in step 3 with it, using the previous version's ZIP as the older bundle.

### 7. Decide go or no-go

Answer each question in the evidence record below. Every answer must be yes for a go. A no for any item is a no-go, and the follow-up work belongs in the next milestone's RFC.

- Did `package`, `stage`, and `verify-stage` pass, and were the required checks green on the staged commit?
- Did the staged archive launch and complete the play checklist on each of macOS, Windows x64, and Linux, with a recorded browser-download digest equal to the verified digest?
- Is every first-run prompt documented in the [building guide](../docs/building.md#limits), with a way past it, or a recorded decision that it blocks players?
- Did the web build install, work offline, and replace itself after every window closed, on a real HTTPS origin?
- Did someone outside the project follow the guides to build, package, sign, and verify a small game, and are all of their blocking questions fixed?
- Has a maintainer who did not write this milestone followed this runbook and staged a version?
- Is there no unresolved private security report affecting a staged artifact?

A go does not enable the production channel. That needs a separate proposal that names the key, environment, URL, and approvers, and a separate maintainer authorization.

## Verification

A completed run leaves these facts, which a reviewer can check without trusting the person who ran it:

- A prerelease `beacon-staging-v$VERSION` with the four archives, `SHA256SUMS`, and `update.json`, marked immutable by GitHub:

  ```sh
  gh release view "beacon-staging-v$VERSION" --repo "$REPO" --json isImmutable,isPrerelease,assets \
    --jq '{isImmutable,isPrerelease,assets:[.assets[].name]}'
  ```

- A channel manifest that verifies with the public key and names `$VERSION`, from the command in step 5.
- The `verify-stage` job log for the run, ending with a line that starts `update smoke: goje-beacon $VERSION verified on`.
- The candidate's run ID and commit, and one evidence entry per machine and per browser, in the form below, added to the RFC that governs the milestone. Do not claim a system that has no entry.

| Source | System | Hardware and driver | Archive digest | First-run prompts | Result |
| --- | --- | --- | --- | --- | --- |
| Run ID or staged version | macOS version, arm64 | GPU | `sha256:…` | Gatekeeper steps | Checklist outcome and exit status |
| Run ID or staged version | Windows version, x64 | GPU and driver | `sha256:…` | SmartScreen steps | Checklist outcome and exit status |
| Run ID or staged version | Linux distribution, x64 | GPU and driver | `sha256:…` | Desktop file and permission steps | Checklist outcome and exit status |
| Run ID or staged version | Browser and version, operating system | Not applicable | `sha256:…` of the web ZIP | Install prompt | Offline start, version change after closing all windows |

## Recovery and escalation

- **A bad version is published.** A signed channel accepts only newer versions, and a published tag and immutable release cannot be reused. Fix the problem on `main`, choose a new, higher version, and run the procedure again. Clients that already verified the bad version stay on it until they check again. Do not delete the bad release as a rollback; deleting it can make that version unavailable but does not make its tag reusable, and the channel will still name a version that no longer downloads until you publish the fix.
- **The web build is bad.** The service worker installs a new worker whenever any file differs, not only when the version is newer, so re-upload the previous bundle to roll the web build back. Players receive it once every window of the page has closed.
- **A candidate fails.** Nothing is published, so fix `main`, build a new candidate, and start again. Artifacts expire on their own.
- **A staging step failed.** Stop, keep the logs and the output of the command, and do not retry with a different key, repository, or tag. If a job failed after publishing a prerelease but before moving the channel, the channel still names the earlier version; stage a newer version.
- **A signing key may be exposed.** Stop all staging. Do not use or print the key. The channel has no key rotation or revocation, so report the exposure to the maintainers privately following [SECURITY.md](../SECURITY.md) and wait for a decision before staging again.
- **You found a vulnerability, or a verification you expected to fail succeeded.** Do not post it publicly. Follow [SECURITY.md](../SECURITY.md).
- **The documentation is wrong or missing.** Record the exact step where you were blocked and what you tried, then change the document or open an issue. An independent trial's blocking question is a defect, not a failure of the reader.

# Release the framework

## When to use

Use this section to publish a version of the Goje module and toolchain, as opposed to a Beacon staging version. The [stability specification](../specs/stability-m55.md) is the contract. No release exists yet; the planned first version is `v0.1.0`. A maintainer does every step, and no tool does one without that maintainer's authorization. Pushing a tag and publishing a release are **Authorization** steps.

## Release steps

1. Choose the version by the [rules](../docs/stability.md#version-numbers). When a previous tag exists, run `make api-check BASE=PREVIOUS_TAG` and confirm that the notes list every incompatible change.
2. Bump the version that readers are told to install, in the release commit and before the tag, because the module's files at the tag are what readers of that version see and a tag is never moved. Change `README.md`, `docs/first-game.md`, `docs/building.md`, `docs/stability.md`, every page in `docs/tutorial/`, and the supported minor release in [`SECURITY.md`](../SECURITY.md) to the new version. `make docs-check` runs `scripts/check-versions.py`, which fails when these pages disagree, and, on a tagged commit, when they name a version older than the highest tag.
3. Run the go or no-go list below on the release commit, which has the bumped pages.
4. Push the tag on that commit. The release workflow packages the playground and Beacon on the three systems and drafts the release with `SHA256SUMS`.

   ```sh
   git tag vX.Y.Z COMMIT
   git push origin vX.Y.Z
   ```

5. Write the notes: the changes, every incompatible change, every moved hash, a raised Go version, and a statement of what is signed.
6. Publish the draft, then run the post-publish check. The first run may need a few minutes while the module proxy learns of the tag. It changes no file of the repository, so a failure here is answered with a new patch release.

   ```sh
   scripts/smoke-goje-new-release.sh vX.Y.Z
   ```

7. Close the registry entries that the release settles, with the tag in the entry.

A tag is never moved or deleted. A bad release is answered with a newer patch release and a `retract` line in `go.mod`.

## Go or no-go list

Every answer is yes for a go. Record each answer with its evidence.

### Bar one: a preview release (`v0.x`)

1. The required checks of the commit are green in CI: `make check`, the race tests, the WebAssembly tests, and the smokes that CI runs.

   ```sh
   gh run list --workflow check.yml --repo "$REPO" --commit COMMIT
   make check && make test-race && make test-wasm
   ```

2. The pinned hashes hold on `amd64`: `make test-linux-amd64`.
3. The tier test passes, `make api-check BASE=PREVIOUS_TAG` has been run when a previous tag exists, and the notes list every incompatible change: `go test ./cmd/goje`.
4. The documentation is current: `make docs-check`, which includes the version pages of step 2 of the release steps, and every specification and guide that the release changes was updated.
5. `goje new` built with a version writes no `replace` and a `go` line equal to Goje's minimum, and the rehearsal with a local mirror passes: `go test ./cmd/goje` and the rehearsal of `scripts/smoke-goje-new-release.sh` against a local git mirror of a temporary tag.
6. `govulncheck` reports nothing reachable: `make vuln`.
7. No private security report affecting the release is unresolved. Evidence: the maintainer's statement.
8. The registry has no Open entry that the release would make false, and each remaining gap that affects a user is named in the notes. Evidence: [`gaps.md`](../gaps.md).
9. The notes say that the artifacts are unsigned, if they are.

### Bar two: a stable release (`v1.0.0`)

All of bar one, and:

10. The gate of the [verification runbook](verification.md) has a real result for each system: Windows and Linux on hardware, Safari, a touch phone, a real gamepad, and the signed installers on clean machines, so that G1 to G4, U4 to U6, and G43 are Closed. Evidence: the filled evidence tables of that runbook.
11. A second maintainer followed this list and this runbook. Evidence: that maintainer's recorded run.
12. The post-publish check passed for the preview releases that came before it: `scripts/smoke-goje-new-release.sh vX.Y.Z` for each, with its recorded output.
13. Hero has been played by people, with the results recorded, so that U1 to U3 are Closed or accepted with the recorded numbers. Evidence: the registry entries.
14. The tier table was reviewed against the games that people built, and each Stable package has been used by a game outside this repository. Evidence: the review record and the names of those games.

## A production update channel

Releasing the framework does not enable an update channel for Beacon or Hero. A production channel needs a separate proposal that names the key, the environment, the URL, and the approvers, and a separate maintainer authorization. A studio that runs a channel for its own game follows [Run an update channel for your game](../docs/update-channel.md).
