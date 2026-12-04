# Contributing to Goje

Goje has a Go module and a playable desktop and browser playground. Design feedback and documentation fixes are welcome. See the [project overview](docs/README.md) for the current scope.

## Propose and submit a change

1. Search the [issue tracker](https://github.com/krapht-foundation/goje/issues) before opening an issue. For a new subsystem, dependency, public API, or asset format, discuss the problem, alternatives, and desktop and web implications before implementing it.
2. Keep the change focused. Explain the user-facing problem, what changed, and what you verified. For performance claims, include the workload, target, and comparable before-and-after measurements.
3. Use the Go version in `go.mod` or a newer supported release. Run `make fmt` for formatting and `make check` for the read-only quality gate. While you work, `make fmt-changed` and `make check-changed` do the same for your change only, as described in [Scoped checks](#scoped-checks). For rendering, input, or other playground changes, run both smoke targets from the [playground guide](docs/playground.md) and name any target you could not verify.
4. Update [public documentation](docs/README.md) when behavior or usage changes. Use plain, complete sentences and distinguish existing features from plans. Use relative links within the repository and check that examples and commands match the current project.

GitHub Actions checks each pull request and each push to `main`. A new commit cancels older runs for the same pull request. A pull request runs the scoped targets against its base branch, and a push to `main` runs every check in full. The Go checks, the race detector tests, the WebAssembly tests, the Ubuntu smokes, and the Windows checks run as parallel jobs. A pull request that changes only documentation runs the link check and skips the other jobs. The smoke job runs both graphical smoke targets and caches the Chromium build selected by `package-lock.json`; it installs missing system libraries when the runner image does not provide them.

### Scoped checks

`make fmt-changed`, `make fmt-check-changed`, `make lint-changed`, `make test-changed`, `make test-race-changed`, `make test-wasm-changed`, and `make check-changed` run the matching full target on your change only. The change is every file that differs from `BASE`, including uncommitted, untracked, deleted, and renamed files. `BASE` defaults to the merge base with `origin/main`; override it with, for example, `make check-changed BASE=HEAD~1`.

Formatting covers the changed Go files. Lint and tests cover each package whose directory tree holds a changed file, which includes embedded files and test data, each package that imports one of those, directly or through its tests, and each package whose Go files name a changed path with a literal relative path such as `"../playground"`. A change to `go.mod`, `go.sum`, `Makefile`, `tools.mk`, `.golangci.yml`, `scripts/`, or `.github/` runs the full targets instead. Markdown files and the documentation directories select no Go checks; `make check-changed` runs the link check whenever any file changed. With no change, the targets do nothing.

The full targets remain the gate. CI runs them on each push to `main`, and a release starts from a `main` commit whose full run passed. A test that reads another package's files through a path built at run time is checked only by the full run. Lint uses no `--new-from-rev` option, because it would hide a new finding on an unchanged line in a caller.

## Compatibility rules

The [stability guide](docs/stability.md) lists each package's tier, and the [stability specification](specs/stability-m55.md) is the contract.

- **Tiers.** A package is Stable, Preview, or Not covered. A new package needs a row in the table of `docs/stability.md`, and a test fails without it. An incompatible change to a Stable package, to a format, to a deterministic result, or to the command line of `goje` needs a deprecation in an earlier release and lands in a minor release.
- **Deprecation.** Add a doc comment paragraph that begins `Deprecated:` and names the replacement, such as `// Deprecated: use NewThing instead.` The deprecated identifier keeps working and keeps its tests.
- **Notes.** A change needs a note for the release when it is incompatible, deprecates something, moves a pinned hash, raises the Go version in `go.mod`, or changes what is signed. Put the reason in the pull request description so the maintainer can copy it.
- **Pinned hashes.** Do not update a pinned hash of a deterministic package or game to make a test pass. A moved hash is a deterministic change: explain it, list it in the pull request, and change the pinned value only when the change is intended.
- **API check.** `make api-check BASE=TAG` compares the Stable packages with the tag `TAG` and prints the incompatible and the compatible changes. It exits non-zero when an incompatible change exists, unless the environment variable `API_BREAK_OK` is set. It needs a previous tag, so it cannot run before the first release.

## Document code for maintainers

- Keep the code readable on its own. Use names that reflect the game or engine concept, keep ownership visible, and prefer straightforward control flow. Write comments in plain, complete sentences for a contributor who has not seen the original discussion.
- Give each engine package a package comment that tells readers what it owns, where it is used, and which responsibilities belong elsewhere. Use Go doc comments for exported APIs. Document observable behavior and, where relevant, units, ownership, lifetimes, call order, failure behavior, and thread or game-loop requirements. Add a short subsystem guide when the explanation spans packages or platforms; link to the relevant specification and decision rather than copying them.
- Explain the **why** next to the code that depends on it. A useful comment explains why the host drops overdue ticks after a stall or when a renderer may reuse a frame buffer. It does not narrate the loop or restate the assignment. Apply the same rule to build files, scripts, and tests: document non-obvious constraints, not routine syntax. Where an optimization changes how the code works, explain the tradeoff and link to measurements when available.
- Keep comments, examples, and design links current when behavior changes. Review documentation with the code: a new contributor should be able to find the entry point, understand the invariants, and verify a change without needing the original author's context.

## Script documentation

Use JSDoc in first-party JavaScript, including `.mjs` and inline scripts in HTML. Describe module purpose and document functions with parameter and return types and any relevant failure or ownership details. For Python, use PEP 257 docstrings for modules, classes, and functions, with type annotations on function signatures. Do not edit generated or vendored scripts to add documentation.

## Specs, decisions, and proposals

Record accepted behavior and verification criteria in `specs/`, and record architecture decisions with their rationale in `decisions/`. Use `rfcs/` when a proposal needs review before it becomes an accepted decision or specification. The [playground specification](specs/playground.md) and [first architecture decision](decisions/0001-first-runtime-and-tooling.md) are examples.

The [M1 runtime foundation RFC](rfcs/0002-m1-runtime-foundation.md) keeps the approved milestone plan and links to the accepted runtime specification and architecture decision. Follow that pattern rather than maintaining duplicate contracts.

Record each gap and uncertainty that a milestone or review finds in the [gaps registry](gaps.md), in the same change that finds it, and update its status when work changes it. A milestone's RFC lists its results; the registry is where an unresolved result is tracked after the RFC closes.

The [authoring templates](.ai/README.md#authoring-templates) provide starting outlines for specs, decisions, and proposals. Dependabot checks the root Go module, npm tool dependencies, and GitHub Actions weekly. Go tools pinned directly in [`tools.mk`](tools.mk) are updated separately.

By participating, you agree to the [code of conduct](CODE_OF_CONDUCTS.md). Report security concerns through the [security policy](SECURITY.md), not a public issue.
