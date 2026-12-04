# Sign a release

This guide is for the maintainers of a repository that uses [the release workflow](../.github/workflows/release.yml) to sign macOS and Windows builds and their installers. It states what to configure. The [building guide](building.md#installers) explains the flags, and the [specification](../specs/installers-m54.md) states every rule.

The Goje project has not configured any of this, so none of its releases are signed or notarized. The workflow was checked for syntax, and the unsigned path and the Windows installer's install and uninstall run on GitHub's hosted runners. Developer ID signing, notarization, Authenticode, SmartScreen, and Gatekeeper have never run against a real identity. Treat a first signed release as a test, and do not call a release signed until the [clean-machine gate](../runbook/verification.md#signed-installers-and-installing-an-update) has passed.

## What the workflow does

Signing is off unless the repository variable `GOJE_SIGNING` is `true`. When it is not, the macOS and Windows `package` jobs print `signing is off: GOJE_SIGNING is not true`, build exactly the archives they always built, write no installer, and do not touch an environment or a secret. The Ubuntu job always writes a `.deb`, which needs no secret and is not signed.

When `GOJE_SIGNING` is `true`:

- The macOS and Windows `package` jobs run in the environment `release-signing`, which is the only place they can read the secrets below.
- macOS runs `goje package -after-build scripts/sign/macos.sh -installer`. The script signs the app with the hardened runtime, notarizes it, and staples the ticket. `-installer` writes the disk image and signs it, and a later step notarizes and staples the image.
- Windows runs `goje package -after-build .build/sign-windows.cmd -installer`. `-after-build` starts a program, so the workflow writes a two-line `.cmd` that starts `scripts/sign/windows.ps1` through PowerShell. The script signs `NAME.exe`, and a later step signs each `setup.exe` with the same command.
- A half-configured set fails the job instead of shipping unsigned files.

The installers join the release files and the combined `SHA256SUMS`. They are not in a package's `SHA256SUMS` or in `update.json`, and the staging job passes only the archives to `goje manifest`. The job `installers-smoke` builds the Windows installer without secrets on every run, installs it silently, checks the files and the uninstall entry, and removes it again.

## Configure it

1. Create the environment `release-signing` under **Settings → Environments**. Add required reviewers, so that every signing run waits for approval. Restrict it to the branches and tags you release from.
2. Add the secrets below to that environment, not to the repository, because a repository secret would reach every job.
3. Set the repository variable `GOJE_SIGNING` to `true` only when everything you need is in place. Set it to anything else, or delete it, to return to unsigned builds.

### macOS

You need an Apple Developer Program account and a Developer ID Application certificate.

| Name | Value |
| --- | --- |
| `GOJE_CODESIGN_IDENTITY` | The identity's name, such as `Developer ID Application: Your Name (TEAMID)`. |
| `GOJE_CODESIGN_CERTIFICATE_P12` | The certificate and its private key exported as a `.p12` file, encoded with `base64`. |
| `GOJE_CODESIGN_CERTIFICATE_PASSWORD` | The password of that `.p12` file. |
| `GOJE_NOTARY_APPLE_ID`, `GOJE_NOTARY_TEAM_ID`, `GOJE_NOTARY_PASSWORD` | The Apple ID, its team ID, and an app-specific password created at appleid.apple.com. |
| `GOJE_NOTARY_KEYCHAIN_PROFILE` | An alternative to the three above: the name of a `notarytool` keychain profile that already exists on the runner. A hosted runner starts clean, so this fits only a self-hosted runner. |

The workflow imports the `.p12` into a temporary keychain on the runner, which is discarded with the runner. The names with `CERTIFICATE` are the workflow's, and Goje itself never reads them. The signing script and the workflow pass credentials by environment, never by a file or a log line, and GitHub masks the secrets in logs. Do not add steps that print them.

### Windows

| Name | Value |
| --- | --- |
| `GOJE_SIGN_COMMAND` | A command that signs the file named by its last argument, such as a `signtool sign` line. The script splits it on spaces, so a program path with spaces needs a wrapper script. |

The command runs on a hosted Windows runner, which has `signtool` from the Windows SDK. It must find its own credentials, so put any that it needs into the same environment as further secrets and read them in a wrapper script that you commit. A command that fails fails the job.

One way to provide the command is Azure Artifact Signing (earlier called Trusted Signing), where `signtool` loads Microsoft's dlib and a metadata file. The line below follows Microsoft's documentation and was not run for this guide. The dlib and the JSON file must exist on the runner, so a step that you add before the build must download or write them, and the account's credentials reach `signtool` through the `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, and `AZURE_CLIENT_SECRET` environment variables of that step, which you add to the `package` job's build step.

```text
signtool sign /v /fd SHA256 /tr http://timestamp.acs.microsoft.com /td SHA256 /dlib C:\signing\Azure.CodeSigning.Dlib.dll /dmdf C:\signing\metadata.json
```

Microsoft's hosted action `azure/artifact-signing-action` signs the files in a folder and does not take part in `-after-build`, because it cannot run in the middle of `goje package`. You can use it for the installers by adding a step after the build, pinned by the full commit SHA of a release that you have read, like every other action in the workflow. It cannot sign the executable before it is archived. Do not use the action alone and call the archives signed.

The generated uninstaller is not signed in this release, so Windows may name no publisher for it.

## When notarization is rejected

`macos.sh` and the workflow require the status `Accepted`. Otherwise they print the notary log and fail, and nothing is published. Read the log's issues first. The usual causes are:

- A binary signed without a secure timestamp or without the hardened runtime. The script passes `--timestamp --options runtime`, so this points to a file that something else added after signing.
- An unsigned executable inside the bundle. Goje's bundle holds one executable, so check that `-after-build` ran, which it prints.
- A certificate that is not a Developer ID Application certificate, or one that has expired or been revoked.
- Credentials that Apple refused, such as an app-specific password that was revoked, or a team ID that does not match the Apple ID.

Fix the cause, then run the workflow again on a new tag. A published tag and an immutable release cannot be reused, so a rejection must come before the release is drafted, which it does. To test the script without an account, run `scripts/sign/macos.sh` on a Mac with `GOJE_CODESIGN_IDENTITY=-`, which signs ad hoc and skips notarization.

## What is still unsigned

The Linux `.deb` and every archive are unsigned by platform signing. The archives and the manifest are covered by the project's Ed25519 key, described in [the building guide](building.md#sign-a-release), and the installers are covered only by the release's combined `SHA256SUMS`.
