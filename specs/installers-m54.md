# Signing, installers, and installing an update, M54

**Status:** Implemented in M54, except for the checks that need a signing identity or a clean machine, which are the [gate](#gate). See [RFC 0054](../rfcs/0054-m54-signing-and-installers.md).

This specification extends [`goje package`](build-m15.md), the [signed manifest](update-m17.md), and the [hosted channel](update-m18.md). The archives, the manifest, the version rules, and the staging channel keep their meaning. With no new flag and no secret, every command writes the same bytes as before.

## Scope and ownership

`cmd/goje` owns the new flags and the installers. The package [`update`](../update/update.go) owns installing a verified archive. The scripts under `scripts/sign/` and the workflow [`release.yml`](../.github/workflows/release.yml) own signing and the use of secrets. The runbook owns the clean-machine gate. Goje never reads, stores, or logs a secret.

## Flags

```text
goje package [the M15 flags] [-after-build PROGRAM] [-installer [-maintainer TEXT]] [PACKAGE]
goje update  [the M18 flags] [-install DIR]
```

| Flag | Rule |
| --- | --- |
| `-after-build PROGRAM` | `package` and `build`, desktop target only. After the desktop output is built and before it is archived, run `PROGRAM DIR PLATFORM NAME`, where `DIR` is `DIR/desktop/PLATFORM`, with the environment of `goje`. A non-zero exit, a missing program, or a change that leaves anything other than regular files, directories, and the files the target requires is an error, and nothing is archived. The program may change file contents and may add files, such as a stapled ticket. Its stdout and stderr are shown. |
| `-installer` | `package` only, with the default `-target all`, because a package always archives the web build. `-after-build` and `-installer` are usage errors when no desktop build happens. After the archives are written, also write the installer of the host's system into `DIR/release/`, as below. Without it no installer is written. |
| `-maintainer TEXT` | With `-installer`, the `Maintainer` field of the Debian package. |
| `-install DIR` | `update` only, with `-file`, `-o`, and `-artifacts`. After the download is verified, install it into `DIR` as below. |

The installers are named `NAME-V-darwin-arm64.dmg`, `NAME-V-windows-amd64-setup.exe`, and `NAME-V-linux-amd64.deb`. They are not listed in `SHA256SUMS` of the package or in `update.json`, and `goje manifest` still accepts only the archives of M18. The release workflow's combined `SHA256SUMS` lists them, because it covers every file of the release.

## Debian package

`-installer` on Linux writes the package from `DIR/desktop/linux-amd64/` in pure Go: an `ar` archive of `debian-binary` (`2.0`), `control.tar.gz`, and `data.tar.gz`. Entries are sorted, owned by root, and carry the source date and fixed modes, so equal inputs give equal bytes.

- `Package` is `NAME`, `Version` is the goje version with `-` replaced by `~`, `Architecture` is `amd64`, `Section` is `games`, `Priority` is `optional`, `Maintainer` is `-maintainer` or `unknown <unknown@example.invalid>`, and `Description` is the name. `Depends` is `libc6, libgl1, libx11-6`, plus the libraries found by the Debian container check below.
- The files are `/usr/lib/NAME/NAME`, the relative symlink `/usr/bin/NAME` to `../lib/NAME/NAME`, `/usr/share/applications/NAME.desktop` with `Exec=NAME`, and `/usr/share/icons/hicolor/512x512/apps/NAME.png`. Nothing else is written, and there are no maintainer scripts.
- The control file has no `Installed-Size` field, and the package has no `md5sums` file.
- A game's data written at run time lives in the user's own directories, which `dpkg --purge` does not touch.

## macOS disk image

`-installer` on macOS writes `NAME-V-darwin-arm64.dmg` with `hdiutil create -srcfolder`, a volume named `NAME`, holding `NAME.app` and a symlink `Applications` to `/Applications`. If `GOJE_CODESIGN_IDENTITY` names an identity, the image is signed with it. Without `hdiutil` the command fails with a message. The image is not reproducible, and the spec makes no claim that it is.

### Signing and notarizing the app

`scripts/sign/macos.sh DIR PLATFORM NAME` is the program that `-after-build` runs on a Mac. It reads `GOJE_CODESIGN_IDENTITY` and, to notarize, `GOJE_NOTARY_APPLE_ID`, `GOJE_NOTARY_TEAM_ID`, and `GOJE_NOTARY_PASSWORD` (an app-specific password) or `GOJE_NOTARY_KEYCHAIN_PROFILE`.

- With none of the variables set, it prints that signing is off and exits 0.
- With the identity but not a full set of notarization variables, or the reverse, it exits non-zero and names the missing one, so a half-configured release fails and does not ship unsigned by accident.
- With a full set, it signs the executable and then the bundle with `codesign --force --timestamp --options runtime -s IDENTITY`, with no entitlements file, checks `codesign --verify --deep --strict`, zips the app with `ditto -c -k --keepParent`, submits it with `xcrun notarytool submit --wait`, requires the status `Accepted` and otherwise prints the log, and runs `xcrun stapler staple` and `xcrun stapler validate`.
- With the identity `-` it signs ad hoc, with the hardened runtime, and skips notarization. This is the mode that is tested without an account.
- It never prints a credential and never writes one to a file. The workflow passes them by environment.

The disk image is then signed, and notarized and stapled by the same variables with `notarytool submit` and `stapler staple` in the workflow, after `goje package -installer`.

## Windows installer

`-installer` on Windows writes `NAME-V-windows-amd64-setup.exe` by running `ISCC` on a script that `goje` generates from `DIR/desktop/windows-amd64/NAME.exe`. `ISCC` is found on `PATH` or at its default install path; without it the command fails with a message.

- The script installs for the current user: `PrivilegesRequired=lowest`, `DefaultDirName={autopf}\NAME`, a Start menu entry, an optional desktop shortcut that is off by default, an uninstaller, and an entry in Settings under Installed apps. `AppId` is derived from the bundle `-id` so that an installer of a later version upgrades the earlier one in place.
- It has no custom code and no administrator rights, and installing needs only the game's files.

`scripts/sign/windows.ps1 DIR PLATFORM NAME` is the program that `-after-build` runs on Windows. It signs `NAME.exe` with the command in `GOJE_SIGN_COMMAND`, run with the file name as its last argument, and with no variable set it prints that signing is off and exits 0. After the installer is built the workflow signs `setup.exe` the same way. The Azure Artifact Signing action signs a folder of files and cannot run as this command, so the guide shows `signtool` with Azure's signing library as the command, and says that the action can be added as a separate step. The generated uninstaller is not signed by this milestone.

## Installing an update

```go
func Install(archive, dir string, opts InstallOptions) (InstallResult, error)
```

`archive` is a file that `update.Save` verified, a `.tar.gz` or `.zip`. `dir` is the directory that holds the installed game: the folder with `NAME.exe` on Windows, with `NAME.app` on macOS, or with `NAME` on Linux. `Install` does not verify the archive's digest, and its caller must have done so, but it treats the contents as untrusted:

- It rejects any entry whose cleaned path is absolute, contains `..`, or starts with a drive or UNC prefix, any link, device, or other special file, a duplicate path, more than 4,096 entries, an entry larger than 1 GiB, or a total larger than 4 GiB, before it writes anything outside a staging directory.
- It extracts into a new directory inside `dir` that is on the same filesystem, with modes of 0o755 for directories and for files that were executable, and 0o644 otherwise.
- It replaces each top-level entry of the archive in `dir`: it renames the old one to `NAME.old` (a numeric suffix if that exists), then renames the staged one into place. If any rename fails, it renames every moved entry back, removes the staging directory, and returns the error, so `dir` is as it was.
- On success it removes the `.old` entries it made, and on Windows, where the old executable cannot be deleted while it runs, it leaves it and reports it in the result. `InstallResult.Leftover` lists the old entries that could not be removed. `Cleanup(dir)` handles what an earlier `Install` left, and a game calls it at start: it removes `NAME.old` entries when `NAME` exists, and when `NAME` is missing, because a process died between the two renames, it moves the aside entry back instead. It also removes abandoned staging directories. An entry of `dir` that ends in `.old` or `.old.N` is treated as such a leftover, so `dir` should hold only the game.
- It never starts a process, and it does not choose a version. A caller has already compared versions with `update.Newer`.

`goje update -install DIR -o TMP` downloads and verifies as before into `TMP`, then calls `Install` with the file it saved, and prints the installed version. It exits non-zero, with `DIR` unchanged, on any failure.

## Release workflow

The workflow changes are optional by secret and leave the unsigned path as it is:

- The `package` job on macOS and on Windows passes `-after-build` with `scripts/sign/macos.sh`, or on Windows a small `.cmd` file that the workflow writes and that starts `windows.ps1`, because a program cannot start a `.ps1` directly. It passes and `-installer` only when the repository variable `GOJE_SIGNING` is `true`, and takes the signing secrets from the protected environment `release-signing`, which has required reviewers. Besides the variables above, the workflow imports the Developer ID certificate into a temporary keychain from the secrets `GOJE_CODESIGN_CERTIFICATE_P12`, a Base64 file, and `GOJE_CODESIGN_CERTIFICATE_PASSWORD`, and `GOJE_SIGN_COMMAND` is a secret, since a command can hold credentials. On Ubuntu it passes `-installer`, since a `.deb` needs no secret.
- With `GOJE_SIGNING` unset, the macOS and Windows jobs print `signing is off: GOJE_SIGNING is not true` and build exactly what they built before.
- A new job `installers-smoke`, with no secrets, builds the Windows installer on the hosted Windows runner, installs it silently with `/VERYSILENT`, checks that the game's files and uninstall entry exist, uninstalls silently, and checks that they are gone.
- The `stage` job is unchanged except that it copies installers to the staging release and leaves them out of the manifest.

## Gate

A release is called signed only after each of these has been run on a clean machine of its system, with the version that was released, and recorded in the [verification runbook's](../runbook/verification.md) results table:

1. macOS: download the disk image in a browser, open it, drag the app to Applications, and open it. Gatekeeper shows no warning beyond the one for a downloaded app that is notarized. `spctl --assess --type execute -vv` says `accepted` with `source=Notarized Developer ID`. Delete the app and the system holds nothing of it.
2. Windows: download the installer in a browser and run it. SmartScreen and the installer's publisher line name the signer, and any warning that remains is explained in the guide. The game starts, appears in Installed apps, and the uninstaller removes it.
3. Linux: `apt install ./NAME-V-linux-amd64.deb` on a clean Debian and Ubuntu, start the game from the menu, and `apt remove` it.
4. Update: on each system, with the previous version installed, `goje update -install` installs the newer signed archive, and the game starts at the new version with no new warning. The system's own signature check passes on the installed files.

## Verification

- `go test ./update ./cmd/goje` covers `Install` and `Cleanup` on fixtures, including every rejection and rollback above, and the installers' file layout and reproducibility for the `.deb`.
- A Debian container installs the `.deb` with `dpkg -i`, resolves the executable's libraries with `ldd`, checks the file list, removes it with `dpkg -r`, and purges it.
- On macOS, a test builds the disk image, mounts it with `hdiutil attach`, checks its contents, detaches it, and runs `scripts/sign/macos.sh` with the identity `-` and with each half-configured variable set.
- The workflow's `installers-smoke` job runs on the hosted Windows runner, and the release jobs run unchanged with no secrets.
- `make docs-check` and the checks of M1 to M53 pass, and the pinned hashes are unchanged.

## Limits

- Notarization, Developer ID signing, Authenticode signing, SmartScreen, and Gatekeeper on a clean machine are not exercised by the checks above. They are the gate.
- The `.dmg` and the Windows installer are not reproducible, and are not signed by the Ed25519 key.
- Installing an update does not patch, does not restart the game, and cannot change a file that the user cannot write.

## References

[RFC 0054](../rfcs/0054-m54-signing-and-installers.md), [build](build-m15.md), [update manifest](update-m17.md), [hosted channel](update-m18.md), [RFC 0020](../rfcs/0020-m19-release-rehearsal.md), and the [release runbook](../runbook/release.md).
