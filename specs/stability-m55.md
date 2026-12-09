# API stability and release, M55

**Status:** Proposed for M55. See [RFC 0055](../rfcs/0055-m55-api-stability-and-release.md).

This specification defines what Goje promises to the people who depend on it, how that is checked, how a version is published, and what must be true before it is. It changes no package's behavior.

## Scope and ownership

`docs/stability.md` is the guide for game authors and repeats the policy below in plain terms. This specification is the contract. the tier test owns the tier check, `make api-check` owns the API comparison, and the [release runbook](../runbook/release.md) owns the go or no-go list. The maintainer owns tagging and publishing.

## Version numbers

Versions follow [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html), written with a leading `v` in tags and in Go's tools. The first release is `v0.1.0`. While the major number is 0, the rules below are the project's own and are stricter than Go's tools require. A `v1.0.0` is cut only when the second bar of the go or no-go list is met.

- A **patch** release (`v0.1.1`) fixes defects and changes no covered API, no format, and no result of a deterministic package.
- A **minor** release (`v0.2.0`) may add to any API, may break a Preview package, and may break a Stable package only as the next section says.
- A tag is never moved or deleted. A bad release is answered with a newer patch release and a `retract` line in `go.mod`.

## Tiers

Every package in the module that is not under `internal/` belongs to exactly one tier. The list is the table in `docs/stability.md`, and the tier test fails when a package from `go list ./...` is missing from it or is listed in two tiers.

| Tier | Packages | Promise |
| --- | --- | --- |
| Stable | `engine`, `engine/action`, `engine/collide`, `engine/effects`, `engine/fixed`, `engine/flow`, `engine/gmath`, `engine/grid`, `engine/lockstep`, `engine/replay`, `engine/rng`, `engine/save`, `assets`, `audio`, `diagnostics`, `font`, `level`, `locale`, `netlink`, `platform`, `project`, `sprite`, `tile`, `ui`, `update`, and the subcommands and flags of `cmd/goje` | An incompatible change needs a deprecation in an earlier release and lands in a minor release, with a note. |
| Preview | `art`, `audio/synth`, `engine/autotile`, `engine/botrun`, `engine/critter`, `engine/curve`, `engine/daycycle`, `engine/desync`, `engine/dynamics`, `engine/enginetest`, `engine/flutter`, `engine/gfx`, `engine/inventory`, `engine/matchlog`, `engine/ode`, `engine/rigid`, `engine/ring`, `engine/rollback`, `engine/statefields`, `engine/steer`, `engine/view`, `engine/vision`, `netlink/ws`, `sprite/anim`, `ui/slots`, `ui/toast`, `ui/touchpad`, and every command under `cmd/` other than `cmd/goje` | May change in any minor release, with a note. |
| Not covered | `internal/...`, `examples/...`, `cmd/relay/relay`, and any other package under `cmd/` that is not `package main` | No promise. |

A package may move from Preview to Stable in a minor release, and never the other way. A package that is Stable is not removed without a deprecation.

The flags of `goje new` are Stable, including `-template` and its value `topdown`, and a later release may add values. The source that a template writes is not covered: it is the game's own once written, and a release may write a different one.

### What an incompatible change is

For the exported API of a Stable package, the changes that `apidiff` classes as incompatible: removing or renaming an exported identifier, changing a type, a signature, a method set, a struct's exported fields in a way that breaks a composite literal or an assignment, a constant's value, or an interface in a way that breaks an implementation. It also includes:

- **A format.** A change to a file or wire format that an earlier reader cannot read, or that the earlier version of the specification forbids. The format gets a new version in its own specification, and the new reader keeps reading the old version for the rest of that major version.
- **A deterministic result.** A change that makes `fixed`, `grid`, `collide`, `rng`, `replay`, or `lockstep` return another result for the same inputs. The pinned hashes find it. The change is listed in the notes, with the hashes that moved, and a game's own hashes are the game's.
- **A command line.** Removing or renaming a subcommand or a flag of `goje`, changing the meaning of an exit status, or changing the files that `build` and `package` write for the same inputs.

Adding an identifier, a method to a type that nobody can implement, an optional field, a flag, or a new format version is compatible.

### Deprecation

A deprecation is a doc comment paragraph that begins `Deprecated:` and names the replacement, in a release before the one that breaks it. The release notes of both releases list it. A deprecated identifier keeps working and keeps its tests.

## Go version

The minimum Go version is the `go` line of `go.mod`. A release may raise it in a minor release when a feature needs it, and says so in the notes. `goje new` writes that line into the new module's `go.mod`, taken from a constant that a test keeps equal to Goje's own `go.mod`, and not the version of the toolchain that ran the command.

## Checks

- **Tier test.** A test in `cmd/goje` or at the root reads the table in `docs/stability.md`, runs `go list ./...`, and fails for a package in no tier, a package in two tiers, and an entry that names no package. `internal/` packages are not in the table.
- **`make api-check BASE=TAG`.** It checks out `BASE` into a scratch worktree, runs `apidiff` over each Stable package for `BASE` and the working tree, and prints the changes in two lists: incompatible and compatible. It exits non-zero when the incompatible list is not empty and the environment variable `API_BREAK_OK` is unset. `apidiff` is pinned in `tools.mk` and installed into `.build/tools`. A package that is new since `BASE` is compatible, and one that is gone is incompatible. Without `BASE` it prints a usage line and exits 2. Preview and Not covered packages are not compared.
- **The hashes.** The pinned hashes of the deterministic packages and games are part of the test suite, and the release job runs them on `linux/amd64` as well.
- **After publishing.** `scripts/smoke-goje-new-release.sh VERSION` installs `goje` at `VERSION` from the module proxy, runs `goje new` with no `-replace`, runs `go mod tidy` and a web build in the new directory, and fails unless the `go.mod` it wrote has no `replace` line and requires exactly `VERSION`. A workflow job runs it by hand with the `verify_version` input, and the release runbook runs it as part of the go or no-go list.

## Release steps

A maintainer does these, and none is done by a tool without that maintainer's authorization:

1. Run the go or no-go list below on the commit to release.
2. Choose the version by the rules above, run `make api-check BASE=<the previous tag>`, and confirm the notes list every incompatible change.
3. Push the tag `vX.Y.Z` on that commit. The release workflow packages the playground and Beacon on the three systems and drafts the release with `SHA256SUMS`.
4. Write the notes: the changes, every incompatible change, every moved hash, a raised Go version, and a statement of what is signed.
5. Publish the draft, and run `scripts/smoke-goje-new-release.sh vX.Y.Z`. The first run may need a few minutes while the module proxy learns of the tag.
6. Update the table of supported versions in [`SECURITY.md`](../SECURITY.md).
7. Close the registry entries that the release settles, with the tag in the entry.

## Go or no-go list

Every answer is yes for a go. Each item names its command or its evidence.

### Bar one: a preview release (`v0.x`)

1. The required checks of the commit are green in CI: `make check`, the race tests, the WebAssembly tests, and the smokes that CI runs.
2. `make test-linux-amd64` passes, so the pinned hashes hold on `amd64`.
3. The tier test passes, and `make api-check` has been run against the previous tag when one exists, with every incompatible change in the notes.
4. `make docs-check` passes, and every specification and guide that the release changes is current.
5. `goje new` with a built version has no `replace` and a `go` line equal to Goje's minimum, and the rehearsal with a local mirror passes.
6. `govulncheck` reports nothing reachable.
7. No private security report affecting the release is unresolved.
8. The registry has no Open entry that the release would make false, and each remaining gap that affects a user is named in the notes.
9. The notes say that the artifacts are unsigned, if they are.

### Bar two: a stable release (`v1.0.0`)

All of bar one, and:

10. The gate of the [verification runbook](../runbook/verification.md) has a real result for each system: Windows and Linux on hardware, Safari, a touch phone, a real gamepad, and the signed installers on clean machines, so that G1 to G4, U4 to U6, and G43 are Closed.
11. A second maintainer followed this list and the release runbook.
12. The post-publish check passed for the preview releases that came before it.
13. Hero has been played by people, with the results recorded, so that U1 to U3 are Closed or accepted with the recorded numbers.
14. The tier table was reviewed against the games that people built, and each Stable package has been used by a game outside this repository.

## Production update channel

A production channel is the [M18 channel](update-m18.md) for a game that real players use. A studio runs its own from `docs/update-channel.md`, which describes the layout, the manifest, the key, the immutable files, and the checks for any host. The project does not enable a channel for Beacon or Hero. That needs a proposal that names the key, the environment, the URL, and the approvers, and the maintainer's separate authorization, as [the release runbook](../runbook/release.md) already says.

## Verification

- The tier test, and a test of it with a package added and removed in a scratch table.
- `make api-check` against an earlier commit of this repository as `BASE`, with an unchanged tree, with a symbol removed from a Stable package in a scratch worktree, with a symbol added, and with a change in a Preview package.
- `go test ./cmd/goje` covers that `goje new` writes no `replace` and Goje's minimum `go` line when built with a version, and keeps the `-replace` path. It also writes the `topdown` template, whose name has a hyphen that its saved settings cannot hold, vets and tests that game on the desktop, vets it and compiles its tests for WebAssembly, and checks that `-template` refuses an unknown value and refuses to combine with `-empty`.
- The rehearsal of `scripts/smoke-goje-new-release.sh` against a local git mirror of a temporary tag in a temporary clone, with the tag and the clone removed afterward.
- The list above run on the current commit, with each answer recorded in the RFC.
- `make docs-check` passes, the checks of M1 to M54 pass, and the pinned hashes are unchanged.

## References

[RFC 0055](../rfcs/0055-m55-api-stability-and-release.md), the [release runbook](../runbook/release.md), the [verification runbook](../runbook/verification.md), [RFC 0020](../rfcs/0020-m19-release-rehearsal.md), [`SECURITY.md`](../SECURITY.md), and the [registry](../gaps.md).
