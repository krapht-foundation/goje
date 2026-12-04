# RFC 0054: M54 — Signing and installers

**Status:** Implemented for everything that runs without an identity. Signing, notarization, and the clean-machine gate are not run; see [Results](#results). The artifacts, flags, workflow, and update rules are in [the signing and installers specification](../specs/installers-m54.md).

## Problem and goal

A player who downloads a Goje game today gets an archive, and the first start is a warning. [The building guide](../docs/building.md#what-you-get) says that macOS refuses an app that is not notarized until the player chooses **Open Anyway** in System Settings or removes the quarantine mark in Terminal, that Windows SmartScreen may stop an executable that is not Authenticode-signed, and that Linux players copy three files by hand. [`goje update`](../specs/update-m18.md) downloads and verifies a newer archive and stops there: nothing installs it. [RFC 0020](0020-m19-release-rehearsal.md) deferred signing until there was evidence of the prompts and a maintainer's decision to buy an identity.

The roadmap asks for notarization on macOS, Authenticode on Windows, installers, and installation of a verified update, and for the evidence that "a clean machine installs, updates, and removes a game with no warnings that the project cannot explain."

The goal is the machinery that a maintainer with signing identities can switch on, an installer for each desktop system, and an update that replaces an installed game safely. Everything that can be built and tested without an identity is built and tested here. What needs an Apple account, a Windows signing account, and clean machines is written down as a gate and is not claimed.

## What exists

- `goje package` builds a web directory and the host's desktop output, archives them reproducibly, writes `SHA256SUMS`, and with `-sign` writes `update.json`, which binds the game name and version to the digests of the archives under an Ed25519 key ([M17](../specs/update-m17.md)).
- [The release workflow](../.github/workflows/release.yml) packages the playground and Beacon on Ubuntu, macOS, and Windows runners, drafts an unsigned release on a `v*` tag, and signs and stages Beacon from a protected environment on a `beacon-staging-v*` tag ([M18](../specs/update-m18.md)).
- `update.Check`, `update.FileURL`, and `update.Save` fetch a manifest over HTTPS, verify it, and download a named file to a new path after checking its size and SHA-256 digest. Nothing extracts or installs.
- The macOS `.app` is built with an `Info.plist`, and the Go linker gives the executable an ad hoc signature on arm64. The Windows `.exe` is a GUI program with no icon and no signature.
- The hosted runners have what an installer needs: macOS has `codesign`, `notarytool`, `stapler`, and `hdiutil`, and the Windows image lists Inno Setup and WiX Toolset 3. This machine has the macOS tools, has no signing identity, and has Docker for Debian containers.

## What the milestone adds

- **A macOS disk image.** A signed `.dmg` that holds the app and a link to Applications, from an app that is signed with a Developer ID, built with the hardened runtime, notarized, and stapled.
- **A Windows installer.** An Inno Setup program that installs for the current user with no administrator prompt, adds a Start menu entry and an entry in Settings, and uninstalls. The installer and the game are Authenticode-signed.
- **A Debian package.** A `.deb` built in pure Go, so it can be built on any host, that installs the executable, the launcher, and the icon, and removes them.
- **Signing hooks.** `goje package -after-build PROGRAM` runs a program on each desktop output before it is archived, so that the signed and notarized files are the ones in the archive and in the signed manifest. The repository's own signing scripts are those programs. They do nothing without the secrets.
- **Installing an update.** `update.Install` extracts a verified archive next to the installed game and swaps it in with a way back, and `goje update -install DIR` does it from the command line. A game can call it, then restart.
- **A gate.** A list of what must be run with real identities on clean machines before a release is called signed, with the procedure for each.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Identities are the maintainer's | The project writes the hooks and never holds a secret. The Apple Developer ID and notarization credentials, and the Windows signing account, are the maintainer's to buy and to put in a protected environment. [RFC 0020](0020-m19-release-rehearsal.md) already requires separate authorization for this. | Without them the workflow builds the same unsigned files as today. A signed release cannot be tested here. |
| Windows signing by Azure Artifact Signing, or a certificate the maintainer already owns | The signing script takes a signing command, and the workflow shows the hosted Azure action. | The choice of a service is the maintainer's. The script and installer do not depend on it. |
| A per-user Windows install | The Inno script uses the lowest privileges and installs under the user's programs directory. | There is no administrator prompt, and a game can update itself, because its files are writable by the user. A machine-wide install is not offered. |
| Inno Setup over MSI | Inno Setup is installed on the hosted runner, is one text script, and has an uninstaller. | It is not an enterprise deployment format. A studio that needs MSI or MSIX makes its own from the same files. |
| `.dmg` over `.pkg` | A disk image that holds the app is the usual way to hand out a game and needs no installer program. | A `.pkg` can place files outside the app and run scripts, which a game does not need. |
| `.deb` only for Linux | The format is simple and testable here. | Fedora, Arch, and AppImage users keep the archive. A repository, with its own key, is out of scope. |
| Installers are not in the signed manifest | `update.json` still lists only the web archive and the portable archives, and `goje manifest` still rejects other names. Installers are release files with checksums. | An in-game update uses the portable archive, which carries the signed and notarized app and `.exe`. An installer is for a first install. |
| Signed bytes go inside the archives | The hook runs before archiving. The archive then holds the notarized, stapled app and the signed executable, and the Ed25519 manifest is made over those archives. | Two layers of trust, as [M17](../specs/update-m17.md) says: the operating system's for a download, and the project's for an update. |
| Installing an update replaces whole files | `update.Install` renames the old files aside, moves the new ones in, and renames back if anything fails. | It does not patch, does not need a helper process, and works on a running game on macOS and Linux and, by renaming the running executable, on Windows. |
| Nothing is claimed that was not run | Each check below says where it runs. Notarization, Authenticode, SmartScreen, and Gatekeeper behavior on a clean machine are gate items. | The roadmap's evidence is met in part, and the gate says what remains. |

## Plan

1. [`specs/installers-m54.md`](../specs/installers-m54.md): the artifacts, the flags, the signing scripts, the workflow changes, the update rules, and the gate.
2. `update.Install` and `goje update -install`, with tests on fixtures.
3. The Debian package, in pure Go, with a test that installs and removes it in a Debian container.
4. The macOS disk image and the signing and notarization scripts, tested with an ad hoc identity on this machine.
5. The Inno Setup script, the Windows signing script, and the release workflow, checked as far as a machine without them allows.
6. The guide, the runbook gate, the registry, and the record.

## Evidence required

- **Update.** `Install` replaces an installed game from a verified archive and leaves the old files in place when anything fails: a corrupt archive, a path that leaves the target, a link, a full disk simulated by a failing writer, and an interruption between two renames. The replacement of a running executable is tested on macOS and Linux here, and on Windows only on the hosted runner.
- **Debian package.** The same sources give the same `.deb` bytes. In a Debian container `dpkg -i` installs it with no missing dependency, the launcher and icon are where the desktop expects them, `dpkg -r` removes every file, and `dpkg --purge` leaves nothing of the game behind.
- **macOS.** On this machine the disk image verifies and mounts and holds the app and the link, the app signed with an ad hoc identity passes `codesign --verify --deep --strict` with the hardened runtime flag, and the scripts refuse to run with half of the secrets set. The notarization steps are run against Apple's service only when the maintainer has an identity.
- **Windows.** The Inno script compiles and the installer installs, starts, and uninstalls the game on the hosted Windows runner, by a workflow that runs without secrets. Signing is verified there only when the maintainer has configured a service.
- **Without secrets.** The workflow's output for a tag is the same unsigned archives and checksums as before this milestone, and the new jobs skip with a message that says which secret is missing.
- **Gate.** The runbook has a step for each signed artifact on a clean machine of its system, with the warning it must not show and the explanation for a warning that remains.
- The checks of M1 to M53 pass, and the pinned hashes are unchanged.

## Results

- **Update.** `update.Install` and `update.Cleanup` pass table-driven tests in both archive formats under `-race`, including a failure at each of the five renames with a byte-identical directory afterward, every rejection of the specification, a restore after a simulated crash between two renames, and the replacement of a running executable on macOS. A 15-second fuzz run of the archive reader found nothing. `goje update -install` installs through a local HTTPS server and leaves the directory unchanged when it fails.
- **Debian package.** Two builds give equal bytes. A `golang:1.27` linux/amd64 container built Beacon's `.deb`, and a clean `debian:stable-slim` installed it: `dpkg -i` first failed on the missing `libgl1` and `libx11-6`, `ldd` listed only `libm`, `libGL`, `libX11`, and `libc`, and after `apt-get install` the file list was exactly the four files of the specification. `dpkg -r` left nothing.
- **macOS.** On this Mac the disk image verified, mounted, and held the app and the link to Applications. The app signed with the ad hoc identity passed `codesign --verify --deep --strict` and shows the `runtime` flag. The script exits 1 naming the missing variable for each half-configured case, and exits 0 with a message when nothing is set.
- **Workflow.** `actionlint` finds nothing in the changed workflow. The unsigned path prints `signing is off: GOJE_SIGNING is not true` and builds as before.
- **Not run.** Developer ID signing, notarization, stapling, Authenticode, SmartScreen, Gatekeeper, the Inno Setup compile and install, the `installers-smoke` job, the conditional `environment` of the workflow, and every row of the gate. [G43](../gaps.md) records them.

## Deviations from the specification

- `Install` returns a result that lists leftovers, and `Cleanup` restores an entry whose original is missing, because deleting it after a crash between two renames would remove the game.
- `-install` needs `-file`, `-o`, and `-artifacts`. `-maintainer` is a flag of `-installer`.
- The Debian symlink is relative, and the package has no `Installed-Size` or `md5sums`.
- The workflow imports the certificate with two more secrets, makes the sign command a secret, and starts the Windows script through a `.cmd` file. The specification now says so.

## Risks and open questions

- **No real signing has been run.** The scripts are written against the documented behavior of `codesign`, `notarytool`, `stapler`, and the Azure action. A real run may need an entitlement, a flag, or a certificate chain that this milestone cannot find. The notarization service can also reject a build, and the reason is only known then.
- **SmartScreen is about reputation.** A signed executable from a new publisher can still be warned about until it has been downloaded enough. The roadmap's "warnings that the project cannot explain" allows a warning that the guide explains, and the guide says so.
- **Cgo and the hardened runtime.** Goje's desktop host links the system OpenGL and audio libraries. The hardened runtime may need an entitlement for them. None is planned, and a real notarized run decides.
- **Self-update on Windows.** A running executable can be renamed but not deleted, so the old file stays until the next start, and an antivirus program can hold a new file. The code retries and reports an error, and the hosted runner shows only the plain case.
- **Update downgrade.** `Install` does not choose the version. The caller has already checked with `update.Check` that the manifest is newer.
- **Installers are outside the manifest.** A player who downloads an installer trusts the operating system's signature and the checksum on the release page, and not the project's Ed25519 key.

## Out of scope

- Buying, renewing, or storing a signing identity, and the secrets of a maintainer.
- A Linux repository, AppImage, Flatpak, Snap, and a `.rpm`.
- A machine-wide Windows install, MSI, MSIX, and the Microsoft Store, and the Mac App Store.
- Delta updates, background updates, and restarting the game after an update.
- Key rotation and revocation for the Ed25519 manifest key, which [M17](../specs/update-m17.md) leaves out.
- Mobile packages, which [M53](0053-m53-native-mobile.md) decided not to build.
