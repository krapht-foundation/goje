# Build and package a game

`goje build` turns your game's main package into a web directory and a desktop application for the system you build on. `goje package` also writes archives and a checksum file that you can hand to players or attach to a release. The [build specification](../specs/build-m15.md) states every rule exactly.

## Build

Run the command from your game's module, which requires Goje, so that the tool and the engine come from the same version. [Create the game with `goje new`](first-game.md), which requires the release of the tool that you installed. Every game that `goje new` writes has a `Makefile` whose targets `check`, `build`, `serve`, and `package` run the commands below, and whose targets `verify-native-wasm`, `verify`, `shot`, and `smoke` run the [test tools](testing.md) of the same version; `make help` lists them. To get a `goje` executable once, run `go install github.com/krapht-foundation/goje/cmd/goje@v0.6.0`, or `go build -o goje github.com/krapht-foundation/goje/cmd/goje` from that module; every `go run github.com/krapht-foundation/goje/cmd/goje` command below can then be shortened to `goje`.

```sh
go run github.com/krapht-foundation/goje/cmd/goje build -name my-game -version 1.0.0
```

When it finishes, the command prints one line on standard output for each output that it wrote, with the path relative to the current directory when the output is inside it. On a Mac it prints:

```text
web: dist/web
desktop: dist/desktop/darwin-arm64/my-game.app
```

On Linux the `desktop` line names the directory `dist/desktop/linux-amd64`, which holds the executable and its launcher and icon, and on Windows it names `dist/desktop/windows-amd64/my-game.exe`. With `-target web` or `-target desktop` the line of the other target is absent. Messages from the Go compiler and from `codesign` go to standard error.

The package is the current directory unless you name another one, such as `./cmd/my-game`. Useful flags:

- `-o DIR` chooses the output directory, which is `dist` by default.
- `-name` sets the file, bundle, and page name. It defaults to the last element of the package's import path and must use lowercase letters, digits, and hyphens.
- `-version` sets the version, such as `1.2.0` or `1.2.0-beta.1`. It defaults to `0.0.0`.
- `-icon icon.png` uses your 512 × 512 PNG instead of the Goje tomato.
- `-id com.yourstudio.my-game` sets the macOS bundle identifier. Set it before you publish, because the default, `com.example.NAME`, belongs to nobody.
- `-target web` or `-target desktop` builds only one of the two.
- `-tags` passes Go build tags, for example to build a smoke-test variant.

A game does not need a `goje.json`: the command builds one without it. If the package directory has a `goje.json`, the command checks it as `projectcheck` does before it builds. It looks only in the package directory, so a manifest in `assets/`, as a `goje new` game has, is checked by running `projectcheck assets`, which says that there is no `goje.json` and succeeds in a directory without one, as the build does. If it has an `assets.json`, the command also runs `goje assets -check` on the directory and stops the build on an invalid asset or a lock that is missing or stale, as the [asset guide](assets.md#check-and-lock-the-assets) describes.

## Run while you develop

`goje dev [-target web|desktop] [-assets DIR] [-addr ADDRESS] [PACKAGE]` builds the package with the tag `goje_dev` and runs it with its assets read from a directory, so that a changed file reaches the running game without a restart. On the web it serves the page, `game.wasm`, and the assets directory from a loopback address, `127.0.0.1:8090` by default. On desktop it runs the game with `GOJE_ASSETS` set. `goje assets [-check] [DIR]` checks a directory's assets, or the project in its `goje.json` when it has no `assets.json`, and writes `assets.lock.json`. The [asset guide](assets.md#reload-while-you-develop) has the details.

## What you get

`dist/web/` is a complete static site: `index.html`, `game.wasm`, `wasm_exec.js`, `manifest.webmanifest`, `icon-512.png`, and `sw.js`. Upload the directory to any static web host, or serve it locally with any HTTP server, such as `python3 -m http.server -d dist/web`. Opening `index.html` as a file does not work, because browsers do not load WebAssembly from `file:` URLs. Players open the page in a browser with WebGL 2. The canvas fills the window, and the page shows a message if the browser cannot run the game.

The web build is an installable web app. Served over HTTPS, or from `localhost`, the page registers the service worker `sw.js`, which stores every file of the game on the first visit, so the game starts again without a network. Players can install it from the browser's menu, or add it to the home screen on a phone, to start it full-screen like an app. When you upload a new build, browsers fetch the new files in the background but keep running the old version until every tab or window of the game is closed; reloading is not enough. The service worker caches only its own directory, so several games can share a site under different paths. The icon is also offered as a maskable icon, which Android crops to a circle or other shape, so keep a custom icon's subject inside the central 80% circle, as the default tomato does.

`dist/desktop/darwin-arm64/NAME.app` on a Mac is an application bundle. Players drag it into Applications and open it. A bundle that Goje builds is not signed or notarized, so macOS refuses to open it the first time. Players then open **System Settings → Privacy & Security** and choose **Open Anyway**, once. If the app came from a downloaded archive, they can instead run `xattr -dr com.apple.quarantine NAME.app` in Terminal. With an Apple Developer ID, `scripts/sign/macos.sh` signs the bundle with the hardened runtime, notarizes it, and staples the ticket, and `-installer` then writes a signed disk image, so that macOS opens the game without this step. That path needs your own account and has not been exercised by the Goje project against a clean Mac.

`dist/desktop/linux-amd64/` on Linux holds the executable `NAME`, a launcher `NAME.desktop`, and the icon `NAME.png`. Players can run `./NAME` directly. To add it to the desktop's application menu, they copy the executable into a directory on their `PATH`, such as `~/.local/bin`, the launcher into `~/.local/share/applications`, and the icon into `~/.local/share/icons/hicolor/512x512/apps`, or they install the [`.deb`](#installers) with `sudo apt install ./NAME-V-linux-amd64.deb`. Linux has no signing step: the `.deb` carries no signature, and players check it against the release's `SHA256SUMS`. The executable needs OpenGL 3.3 and the X11 libraries that GLFW uses.

`dist/desktop/windows-amd64/NAME.exe` on Windows is the whole game. It is a GUI program, so no console window opens beside it, and it has no icon of its own. Building it needs a C compiler for cgo, such as MinGW-w64 `gcc` on `PATH`. Players need a graphics driver with OpenGL 3.3. An executable that is not Authenticode-signed may trigger SmartScreen on first start, and a build from Goje is unsigned unless you pass [`-after-build`](#installers) a program that signs it: `scripts/sign/windows.ps1` signs with the command in `GOJE_SIGN_COMMAND`. The installer `NAME-V-windows-amd64-setup.exe` is unsigned in the same way unless you sign it, and its generated uninstaller is never signed. Windows x64 was verified on the GitHub-hosted runner with Mesa software OpenGL, not on a physical Windows machine, and the installer's install and uninstall were run only on that runner.

## Package

```sh
go run github.com/krapht-foundation/goje/cmd/goje package -name my-game -version 1.0.0
```

`package` builds as above and then writes `dist/release/`:

- `my-game-1.0.0-web.zip`, the web directory.
- `my-game-1.0.0-darwin-arm64.tar.gz`, `my-game-1.0.0-linux-amd64.tar.gz`, or `my-game-1.0.0-windows-amd64.zip`, the application bundle, the Linux files, or the Windows executable.
- `SHA256SUMS`, which players check with `sha256sum -c SHA256SUMS` on Linux or `shasum -a 256 -c SHA256SUMS` on macOS. On Windows, `Get-FileHash FILE` in PowerShell prints a digest to compare.

The command prints the lines of `build` and then one line for each file in `dist/release/`:

```text
web: dist/web
desktop: dist/desktop/darwin-arm64/my-game.app
checksums: dist/release/SHA256SUMS
release: dist/release/my-game-1.0.0-darwin-arm64.tar.gz
release: dist/release/my-game-1.0.0-web.zip
```

Packaging the same build twice gives identical files, and so does building the same sources again with the same Go and C toolchains. Set `SOURCE_DATE_EPOCH` to choose the time stored in the archives; it is 2020-01-01 otherwise.

To publish for macOS, Linux, and Windows, run `package` on each system. The repository's release workflow does this on GitHub-hosted runners for the playground and Beacon and drafts a release when a `v` tag is pushed; use it as a model for your own. Windows has no execute bits, so a web archive packaged there differs from the Unix one in one file mode; the workflow takes the web archive from Linux and macOS and only the desktop archive from Windows.

## Installers

`goje package -installer` also writes one installer for the system it runs on into `dist/release/`, next to the archives:

- `my-game-1.0.0-linux-amd64.deb` on Linux, written without any tool, and the same bytes for the same inputs. It installs `/usr/lib/my-game/my-game`, a link `/usr/bin/my-game`, a menu entry, and the icon, and `apt remove` takes them away. `-maintainer` sets the maintainer line.
- `my-game-1.0.0-darwin-arm64.dmg` on a Mac, made with `hdiutil`, holding `my-game.app` and a link to Applications. If `GOJE_CODESIGN_IDENTITY` names a signing identity, the image is signed with it.
- `my-game-1.0.0-windows-amd64-setup.exe` on Windows, made by running Inno Setup's `ISCC`, which must be on `PATH` or at its default install path. It installs for the current user without administrator rights, adds a Start menu entry and an entry under Installed apps, and a later version upgrades the earlier one in place. The `-id` flag decides which installed game a new installer replaces.

Without `-installer`, no installer is written. `-after-build PROGRAM` runs `PROGRAM DIR PLATFORM NAME` on the desktop build before it is archived, so that your own script can sign the executable or bundle; a failure stops the packaging. The repository's `scripts/sign/macos.sh` and `scripts/sign/windows.ps1` are such programs, and the [signing guide](signing.md) says how the release workflow uses them.

## Install an update

To run the hosting side for your own players, see [Run an update channel for your game](update-channel.md).

`goje update -manifest URL -key my-game.pub -name my-game -current 1.0.0 -file FILE -o TMP -artifacts URL -install DIR` downloads and verifies a file as above, and then installs it into `DIR`, the folder that holds `my-game.exe`, `my-game.app`, or `my-game`. A game does the same with `update.Install(archive, dir, update.InstallOptions{})` on a file that `update.Save` has verified, and calls `update.Cleanup(dir)` when it starts. Install rejects an archive with a path that escapes `dir`, a link or special file, or too many or too large entries; it swaps each top-level entry in place and puts everything back if any step fails. On Windows the running executable cannot be deleted, so its old copy stays as `NAME.old` until `Cleanup` removes it. Install never starts a process, so the game decides when to restart.

## Sign a release

Checksums show that a download is intact, not who made it. To let players and your game check that a release is yours, make a key pair once:

```sh
go run github.com/krapht-foundation/goje/cmd/goje keygen -o my-game
```

This writes `my-game.key`, the private key, which only you may read, and `my-game.pub`, the public key, in the current directory. Run it outside your repository or add `*.key` to `.gitignore`, and back the key up: anyone who has it can sign releases as you, and if you lose it, existing builds cannot trust your new key. The command never overwrites a key.

Then package with the key:

```sh
go run github.com/krapht-foundation/goje/cmd/goje package -name my-game -version 1.1.0 -sign my-game.key
```

`dist/release/` then also holds `SHA256SUMS.sig`, the signature of `SHA256SUMS`, and `update.json`, a signed manifest of the game's name, version, and archives. With `-installer` as well, on a Mac the command prints:

```text
web: dist/web
desktop: dist/desktop/darwin-arm64/my-game.app
checksums: dist/release/SHA256SUMS
signature: dist/release/SHA256SUMS.sig
release: dist/release/my-game-1.0.0-darwin-arm64.dmg
release: dist/release/my-game-1.0.0-darwin-arm64.tar.gz
release: dist/release/my-game-1.0.0-web.zip
update manifest: dist/release/update.json
``` Publish `my-game.pub` where players can find it. With OpenSSL 3 they check the signature before the checksums:

```sh
openssl pkeyutl -verify -pubin -inkey my-game.pub -rawin -in SHA256SUMS -sigfile SHA256SUMS.sig
```

## Check for updates

Upload `update.json` and the archives to the same directory of your web host. Embed the public key in the game, and use the package `update` to learn whether a newer genuine build exists:

```go
//go:embed my-game.pub
var releaseKey []byte

func checkForUpdate(ctx context.Context, current string) (*update.Manifest, error) {
	key, err := update.ParsePublicKey(releaseKey)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://example.com/my-game/update.json", http.NoBody)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, update.MaxManifest+1))
	if err != nil {
		return nil, err
	}
	manifest, err := update.Verify(data, key)
	if err != nil || manifest.Name != "my-game" {
		return nil, errors.Join(err, errors.New("not a my-game release"))
	}
	if newer, err := update.Newer(manifest, current); err != nil || !newer {
		return nil, err
	}
	return &manifest, nil
}
```

`update.Verify` accepts only a manifest that your key signed, byte for byte, and `update.Newer` refuses the same or an older version, so a replayed old manifest is not an update. To fetch an archive, call `update.Download` with its entry from the manifest; it stops at the signed size and fails if the digest differs, and you discard whatever it wrote if it fails. The [update specification](../specs/update-m17.md) states every rule. To install the verified archive, [call `update.Install`](#install-an-update), or show the player where the download is, or open your release page.

For a hosted channel, [`goje manifest` and `goje update`](../specs/update-m18.md) combine archives from multiple build hosts, sign the final manifest, and check or download one newer build over HTTPS. The check uses a key you obtained independently of the server. The Beacon staging workflow is opt-in; configure and authorize it before using its published URLs.

Name every archive of one release on the command line. `-platforms` is a comma-separated list of the desktop platforms besides the web build, which is always included, and it defaults to none:

```sh
goje manifest -name my-game -version 1.1.0 -sign my-game.key -pub my-game.pub \
  -platforms darwin-arm64,linux-amd64 \
  my-game-1.1.0-web.zip my-game-1.1.0-darwin-arm64.tar.gz my-game-1.1.0-linux-amd64.tar.gz
```

It writes `update.json`, and it refuses to overwrite one. Check a channel with `goje update`:

```sh
goje update -manifest https://example.com/my-game/update.json -key my-game.pub -name my-game -current 1.0.0
```

The command prints the verified version and its files, and exits with status 1 and a message when the signed version is not newer than `-current` or anything fails to verify. To download a file, add `-file my-game-1.1.0-web.zip -o DIR` and `-artifacts https://example.com/my-game/{version}/{file}`, where `{version}` and `{file}` each appear once and `DIR` already exists. The manifest URL must use HTTPS, even on your own machine. To try it before you deploy, serve a directory over HTTPS with a certificate for `localhost` and set `SSL_CERT_FILE` to that certificate for the command.

## Limits

- The desktop build is for the system you run the command on. It needs cgo and works on macOS, Linux, and Windows; elsewhere use `-target web`. Cross-compiling the desktop build is not supported.
- Goje does not generate native Android or iOS projects. Players on phones use the installable web build.
- Goje does not patch an update, restart your game, or change a file that the player cannot write. [Installing a verified update](#install-an-update) replaces the whole game.
- Signing is optional and needs an identity that only you can obtain. Without one, everything Goje builds is unsigned, as the sections above say. The Goje project has not signed or notarized a release yet: its workflow can, once a maintainer configures identities, and it was never exercised against Apple's notary service or an Authenticode certificate. [The signing guide](signing.md) lists what a maintainer sets up.
- The `.dmg` and the Windows installer are not reproducible, and the Ed25519 key does not sign them. Their digests are in a release's combined `SHA256SUMS`, but not in a package's `SHA256SUMS` or in `update.json`.
