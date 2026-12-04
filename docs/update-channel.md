# Run an update channel for your game

This guide is for a studio that wants players of its own game to receive signed updates. It describes a production channel on any static HTTPS host, built from the [M17 manifest](../specs/update-m17.md) and the [M18 hosted channel](../specs/update-m18.md). The [building guide](building.md#install-an-update) covers the single commands; this guide puts them in order.

The Goje project does not run a channel for Beacon or Hero, and it does not enable one. Its only channel is a staging channel for Beacon that exists to test the update path. Enabling a production channel for a game of the project is a decision for its maintainer, made as the [release runbook](../runbook/release.md) says. Nothing in this guide enables anything.

## Layout

A channel is two kinds of URL, both HTTPS:

- **A fixed manifest URL**, for example `https://updates.example.com/my-game/update.json`. It never changes, and each publication replaces the file it serves. Players' games fetch only this URL.
- **Immutable, versioned files**, for example `https://updates.example.com/my-game/v{version}/{file}`. Once a version is published, its files are never changed or removed. The pattern has exactly one `{version}` and one `{file}`.

The game takes the version from the signed manifest and never from the moving URL, so publishing a later version cannot make an earlier manifest name a different file. The manifest names the game, the version, and the size and SHA-256 digest of each file, and the signature covers all of it.

## The key

Create the key pair once, on a machine you trust:

```sh
goje keygen -o my-game
```

This writes `my-game.key`, the private key, and `my-game.pub`, the public key.

- Keep `my-game.key` out of the repository, out of the project folder, out of build and test jobs, and out of logs. A CI system should hold it as a secret of a protected environment that only the release job can read, and the job should delete the file when it ends.
- Embed `my-game.pub` in the game with `//go:embed`, so that players obtain it with the game and not from the channel. Publish it where players can find it as well.

## Build and sign a release

On one system, `goje package -sign my-game.key` writes the archives, `SHA256SUMS`, `SHA256SUMS.sig`, and a signed `update.json`:

```sh
goje package -name my-game -version 1.1.0 -sign my-game.key
```

For a release built on several systems, collect the archives of every host into one folder and sign them together. `goje manifest` fails unless the key matches the public key you give it and the archives are exactly `NAME-V-web.zip` and one archive for each listed platform:

```sh
goje manifest -name my-game -version 1.1.0 -sign my-game.key -pub my-game.pub \
  -platforms linux-amd64,darwin-arm64,windows-amd64 -o update.json \
  my-game-1.1.0-web.zip my-game-1.1.0-linux-amd64.tar.gz \
  my-game-1.1.0-darwin-arm64.tar.gz my-game-1.1.0-windows-amd64.zip
```

The [Beacon release workflow](../.github/workflows/release.yml) does this on GitHub-hosted runners and is a model for your own.

## Choose a host

Any static HTTPS host works if it serves the files unchanged, over TLS, and lets you control which files exist. GitHub, the way Beacon's staging channel uses it, serves the moving manifest from a dedicated branch and each version's files from a release that GitHub locks once it is published. A bucket behind a content delivery network is another choice. Keep the manifest's cache time short, and give the versioned files a long one.

## Publish in order

1. Upload the archives and `SHA256SUMS`, and the version's own copy of `update.json`, to the versioned location.
2. Check that every file downloads over HTTPS.
3. Replace the fixed manifest last.

A manifest that appears before its files sends players to a missing download. A failed publication before step 3 leaves the channel on the earlier version.

## The game side

The package [`update`](../update/channel.go) supplies the steps. `update.ParsePublicKey` reads the embedded key. `update.Check` fetches the fixed URL over HTTPS, verifies the manifest with the key, requires your game's name, and reports whether its version is newer. `update.FileURL` builds the versioned URL of the file for the player's system. `update.Save` downloads it into a folder, checks its exact size and digest against the signed values, and leaves no file when anything differs. `update.Install` then swaps a verified archive into the game's folder, putting everything back on a failure, and `update.Cleanup` runs when the game starts. The game decides when to ask and whether to install; Goje installs nothing without it.

From a terminal, `goje update` does the same:

```sh
goje update -manifest https://updates.example.com/my-game/update.json \
  -key my-game.pub -name my-game -current 1.0.0 \
  -artifacts 'https://updates.example.com/my-game/v{version}/{file}' \
  -file my-game-1.1.0-linux-amd64.tar.gz -o downloads -install /opt/my-game
```

Without `-file` and `-o` it only prints the verified version. Without `-install` it only downloads.

## Roll back

A signed channel never accepts an equal or older version, so there is no rollback by republishing an old manifest. To undo a bad release, fix the problem, choose a higher version, and publish it as above. Players who have installed the bad version stay on it until they check again. Do not delete the bad version's files: the tag or path may not be reusable, and the channel would still name a version that no longer downloads until the fix is up.

## If the key is lost or exposed

The channel has no key rotation or revocation. Games that embed the old public key accept only manifests signed by the old key.

- If the private key is **lost**, you cannot publish another update to those games. Create a new key, embed its public half in a new build, and ask players to install that build by hand. The old channel stays as it is.
- If the private key is **exposed**, stop publishing and treat the channel as untrusted. Ship a new build with a new key as above, and tell players where to get it.

## What to monitor

- That the fixed manifest URL still serves a manifest that verifies with your public key, and names the version you expect.
- That each file of the current version downloads and matches its signed size and digest. `scripts/smoke-update.sh` in this repository is an example of such a check.
- That the certificate of the host is valid and will not expire soon.
- That the private key has been read only by the release job.
- Reports from players whose update check fails, which point to a bad manifest, a missing file, or a wrong key.

## Checklist

1. The key pair was made with `goje keygen`, the private half is stored outside the repository, and the public half is embedded in the build.
2. The version is strictly higher than the one the channel serves.
3. The archives were built from the commit you tested and signed with `goje package -sign` or `goje manifest`.
4. The versioned files and `SHA256SUMS` were uploaded first, and the fixed manifest last.
5. `goje update` with the public key verifies the new version and downloads a file from the live channel.
6. An equal version, a wrong key, and an unlisted file are refused.
7. The previous version's manifest and files are still in place.
