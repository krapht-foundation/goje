# Verify Goje on real systems

## When to use

Use this runbook to check Goje on a system that a hosted runner or the development machine cannot stand in for: a Windows PC, a Linux desktop, Safari, Firefox, a phone, an installed web app window, or a real gamepad. Each procedure produces a report file and a few sentences, which you send to a maintainer. The maintainer records them as described in [Record a result](#record-a-result). The reasons and the evidence required are in [RFC 0052](../rfcs/0052-m52-verification-on-real-systems.md), and the exact report format is in the [verification specification](../specs/verification-m52.md#system-report).

You do not need to know the project. You need the system under test and the items listed in its procedure. Nothing here changes the system, and the reports send nothing anywhere: you send the file yourself.

## What a report is

There are two ways to make the same JSON report.

- **The web report.** The page `web/playground/system.html` shows the browser's facts, and live what you press and tap, with a **Copy** button and a **Save** button that downloads `goje-system-web-TIME.json`. A maintainer serves it with `make serve-web` and opens `http://127.0.0.1:8080/system.html`, or uploads the file to an HTTPS origin for you. It needs no build.
- **The desktop report.** From a checkout, run `go run ./cmd/syscheck -seconds 20`. It opens a window, reads the graphics driver, lists the audio devices and plays a half-second tone, then for 20 seconds shows the joysticks and their buttons as you press them, and finally prints the report and writes it to `goje-system-desktop.json` in the current directory. `-out FILE` chooses another file. It needs the Go toolchain named in [`go.mod`](../go.mod), a C compiler, and a graphical desktop, as [the playground guide](../docs/playground.md#prerequisites) describes.

A report holds the browser or operating system version and the graphics renderer. It holds no name, address, or account. A fact the program could not read is `null`, with a reason under `errors`. Read the file before you send it, and tell the maintainer if you do not want to share the renderer.

While a report page or program runs, do what its screen lists: press every button of a pad, move both sticks, tap with up to five fingers, and press Hero's keys. What you did is stored in the report under `observed`.

## What to send back

For every procedure, send:

1. The report file, unedited.
2. The commit or version you tested, from the run ID or the staged version of the [release runbook](release.md).
3. The system and its version, the hardware (the machine model, the graphics card, and the pad or phone model), and the date.
4. One or two sentences on what you saw, including anything that looked wrong, even if it seems small, and any step you could not follow.

If a step does not work as written, do not guess. Write down the step number and what happened. That is a defect in this document, not a mistake of yours.

## Procedures

Where a procedure says **play Hero**, start Hero as it describes and use the controls in this table, which comes from [the Hero guide](../docs/hero.md).

| Action | Keyboard | Gamepad | Touch |
| --- | --- | --- | --- |
| Move | Arrow keys or WASD | Left stick or directional buttons | Drag a finger on the left half of the screen |
| Swing | Space | South or west button | Tap the large button at the bottom right |
| Dash | Shift | East button or right shoulder | Tap the smaller button beside it |
| Pause | Escape | Start button | None |
| Restart | R at any time | The swing or dash button after the ending | The swing or dash button after the ending |

To build Hero, run the commands from a checkout of the commit under test. The web build goes to `dist/web/`, and the native build to `dist/desktop/PLATFORM/`.

```sh
go run ./cmd/goje build -target web -name hero -version 0.0.0 -o dist ./examples/hero
go run ./cmd/goje build -target desktop -name hero -version 0.0.0 -o dist ./examples/hero
```

### Windows x64

**Closes:** G1 (Windows on hardware, and what its first-run prompts say) and, with the Linux and macOS runs, G2.

**You need:** a physical Windows 10 or 11 x64 PC with a graphics driver that provides OpenGL 3.3, and a browser. To also make the desktop report, install the Go toolchain named in `go.mod` and MinGW-w64 `gcc`, and run the commands from Git Bash.

1. Get the Beacon archive for `windows-amd64` from the candidate or the staged release, as step 1 or step 6 of the [release runbook](release.md) describes. Download it with a browser, so that Windows marks it as downloaded.
2. Extract it with Explorer's **Extract All**, and start `goje-beacon.exe` by double-clicking it. Write down every prompt, including SmartScreen's, and the exact clicks that got past it. If it could not be passed, say so.
3. Play the [play checklist](release.md#play-checklist) through, including the music and the sound effects. Then close the window and confirm that no error message appears. If you can, start it once from a terminal and report its exit status, which should be 0.
4. If you installed the toolchain, in a checkout run `go run ./cmd/syscheck -seconds 20`. Otherwise skip this step and say so.
5. Build and play Hero with the commands above, or use the Hero archive of the same release.

**Expected:** the game opens, the checklist passes, and the exit status is 0. SmartScreen may warn about an unsigned program; the warning is expected and must be written down, not avoided.

**Send back:** the items above, the Windows version, the graphics card and driver version, the archive's SHA-256 digest from `Get-FileHash`, each prompt, and `goje-system-desktop.json` if you made it.

### Linux desktop

**Closes:** G1 (Linux on hardware, and its first-run behavior) and, with the Windows and macOS runs, G2.

**You need:** a physical Linux desktop with a hardware OpenGL 3.3 driver and X11 or XWayland, not a virtual machine or a container, because the graphics driver is what is under test. To also make the desktop report, install the Go toolchain named in `go.mod` and the X11 and OpenGL development libraries that [the playground guide](../docs/playground.md#prerequisites) lists.

1. Get the Beacon archive for `linux-amd64`, as step 1 or step 6 of the [release runbook](release.md) describes. Extract it with the file manager's default extractor, or `tar -xzf`.
2. Start the game from the file manager as a player would, and then once from a terminal. Write down any permission step, such as making the file executable, and any error the terminal prints.
3. Play the [play checklist](release.md#play-checklist) through. Confirm that the exit status of the terminal run is 0 after you close the window.
4. If you installed the toolchain, in a checkout run `go run ./cmd/syscheck -seconds 20`.
5. Build and play Hero with the commands above, or use the Hero archive of the same release.

**Expected:** the game opens on the first try, the checklist passes, and the exit status is 0. The report's `graphics.renderer` names your graphics card, not `llvmpipe` or another software renderer. If it names one, say so: the check then did not exercise a hardware driver.

**Send back:** the distribution and version, the desktop environment and whether it uses X11 or Wayland, the graphics card and driver, the archive's digest from `sha256sum`, and `goje-system-desktop.json` if you made it.

### Safari on macOS

**Closes:** G3 for Safari, and U6 for Safari. Playwright's WebKit is a different program and does not close this item.

**You need:** a Mac with Safari, and an HTTPS origin and path that you control, as in step 3 of the [release runbook](release.md#3-verify-the-candidates-web-build). A maintainer serves the web build from `localhost` on the same Mac instead if no HTTPS origin exists: Safari treats `http://127.0.0.1` as a secure context, and the result then says so.

1. Make the web build with the Hero command above, and put `web/playground/system.html` into `dist/web/` beside `index.html`. Serve `dist/web/` over HTTPS, or locally with `python3 -m http.server -d dist/web 8080`.
2. Open a **Private** Safari window and visit `/system.html`. Press **Save** and keep the file. Then do what the page lists: press the keys of Hero's controls.
3. Visit the Hero page at the same origin, in a normal window. Check that the title screen's text is clean at the screen's size and when you zoom the page to 150 percent, with no smeared, doubled, or dark-edged letters, and that the picture is not blurred. Press Enter, play a game with the keyboard, and listen for music and sounds. Safari may block sound until you press a key; write down whether the first sound waited for a key.
4. Reload the page, then turn off the network in the Mac's settings and reload again. Write down whether it starts from the cache.
5. Take one screenshot of the title screen and one of the play screen at the same window size. Send them with the report.

**Expected:** Hero loads and plays, the text is clean, and `graphics` in the report shows a WebGL version. Differences from Chromium are findings, not failures.

**Send back:** the Safari and macOS versions, the Mac model, the report, the two screenshots, and what you wrote in steps 3 and 4.

### Firefox on a desktop

**Closes:** G3 for Firefox, and U6 for Firefox. Run it on each desktop system that the maintainers want a Firefox result for; a result for one system is not used for another.

**You need:** Firefox on Windows, Linux, or macOS, and the same web build as in the Safari procedure.

1. Follow steps 1 to 3 of the Safari procedure in Firefox, in a Private window.
2. Check that the canvas fills the window and that touch or keyboard input reaches the game after you click it once.
3. Reload, then choose **File → Work Offline** and reload again. Write down whether it starts from the cache. Firefox does not offer to install a web app on desktop, so do not look for it.
4. Take the two screenshots as in step 5 of the Safari procedure.

**Expected:** as for Safari. A difference from Chromium in how text looks, because the build turns WebGL multisampling off, is the finding that U6 asks for.

**Send back:** the Firefox version, the operating system and version, the graphics card, the report, the two screenshots, and your notes.

### A touch phone

**Closes:** G3 for a touch device, and U4, whether the layout is comfortable.

**You need:** a phone, which is an iPhone with Safari or an Android phone with Chrome, and an HTTPS origin that serves the Hero web build and `system.html`. A page on a local network address over `http` is not a secure context, so the gamepad API, the service worker, and installation do not work there; do not use one.

1. Open `/system.html` on the phone. Hold the phone as you would to play. Tap with one finger, then with two, three, four, and five. Press **Save** or **Copy** and keep the report.
2. Open the Hero page. Turn the phone to the orientation you prefer. Press the title screen's start.
3. Move: keep a thumb on the left half and drag in all four directions. Write down whether the stick is easy to reach and whether your thumb hides the hero.
4. Swing: tap the large button at the bottom right ten times in a row. Dash: tap the smaller button beside it ten times. Count the taps that did nothing.
5. Move and swing at the same time, then move and dash at the same time, with two thumbs.
6. Play until the hero wins or loses, and restart with a tap. Write down whether a tap near the buttons hit the wrong one.
7. Open the pause menu, which touch cannot do with a key: write down how you paused, or that you could not.
8. Add the page to the home screen if the browser offers it, and open it from there. Write down whether it opens full-screen.

**Expected:** `maxTouchPoints` in the report is at least 5 for most phones, each tap shows on the page, and you can win a game by touch alone.

**Send back:** the phone model, the operating system and browser version, the report, the count of missed taps and your thumb notes from steps 3 to 6, whether the menu could be reached, and a photo or screenshot if the layout hid something.

### An installed web app window

**Closes:** G3 for an installed window, and the staged web ZIP part of G2.

**You need:** a browser that can install a web app: Chrome or Edge on a desktop, or Safari's **Add to Dock** on macOS. Firefox does not install on desktop. Serve over HTTPS, or from `localhost`.

1. Make the Hero web build and a copy for the report: `cp -R dist/web dist/web-report`, then `cp web/playground/system.html dist/web-report/index.html`. Serve each with its own origin or path, such as `python3 -m http.server -d dist/web 8080` and `python3 -m http.server -d dist/web-report 8081`. A second path on one HTTPS host does the same.
2. Open `http://localhost:8081/` and install it from the browser's install icon or menu. Start the installed app. It must open in its own window with no address bar. Save the report and check that `displayMode` is `standalone`.
3. Open `http://localhost:8080/` and install Hero the same way. Start it from the app launcher, not from the browser. Play with the keyboard: start, swing, dash, and restart.
4. Close the window. Turn off the network, and start the installed Hero again. It must start from the cache.
5. Build a second version with `-version 0.0.1`, put it over `dist/web`, and start the installed app. The old version keeps running. Close every window of the app, start it again, and confirm that the new version is served, as [the building guide](../docs/building.md#what-you-get) says.

**Expected:** the app opens without browser controls, plays, starts offline, and changes version only after every window closed.

**Send back:** the browser, its version, the operating system, the origin, the report, and the result of steps 2 to 5.

### A real gamepad

**Closes:** U5, on desktop and in the browser. Each is a separate result: a pad that works in the browser has not been shown to work on desktop.

**You need:** a USB or Bluetooth gamepad, such as an Xbox, PlayStation, or Switch Pro pad. Connect it before you start the program, and write down how it is connected.

1. In the browser: open `/system.html` in Chrome, Edge, or Firefox, press a button of the pad once to wake it, and check that it is listed with its `id` and `mapping`. A `mapping` of `standard` means that the browser knows its layout; an empty one means that it does not. Press every button, push both sticks to every edge, and press both triggers. Save the report.
2. On desktop: run `go run ./cmd/syscheck -seconds 20`, and press and push the same things while it counts down. Confirm that your pad is listed and whether it has a standard mapping.
3. Open Hero in the browser, and then on desktop, with `go run ./cmd/goje build -target desktop -name hero -version 0.0.0 -o dist ./examples/hero` and the executable in `dist/desktop/`. In each, do the following with the pad only, and do not touch the keyboard after the first press that wakes the pad:
   - On the title screen, move through the menu with the D-pad and then with the left stick, and choose with the south button.
   - In play, move in all eight directions with the left stick, and then with the D-pad. Swing with the south button and with the west button. Dash with the east button and with the right shoulder. Count any that did nothing.
   - Hold the stick still at the center. Write down whether the hero drifts. A drifting hero means that the stick's dead zone is too small for the pad.
   - Press Start in play. It must open the pause menu. Choose the options screen, and rebind the swing to the north button by pressing it. Resume, and check that the new button swings and the old one no longer does.
   - Win or lose, and restart with the swing or dash button.
4. Unplug the pad in the middle of play and plug it back in. Write down what happened.

**Expected:** every row of the gamepad column in the table works, the menu is reachable by the pad alone, and the hero does not drift. A button the report shows but Hero ignores, or the reverse, is a finding that names the button index.

**Send back:** the pad's name and how it is connected, the operating system, both reports, and for each of the two hosts the list of the controls above that failed, with the button index from the report.

### The second maintainer's run of the release runbook

**Closes:** G4.

**You need:** a maintainer who did not write the release runbook, the permissions the [release runbook](release.md#when-to-use) lists, and one machine for each desktop system, or the other procedures of this runbook done by other people.

1. Follow [the release runbook](release.md) from the top to its last step: build the candidate, verify it on each native system, verify the web build, decide whether to stage, and, with the maintainers' authorization, stage the version and verify the staged release. Do not skip a step because it looks obvious, and do not ask the author how to do one.
2. Whenever a step is unclear, wrong, missing a command, or needs knowledge that the runbook does not give, stop. Write down the step number, what you expected, and what you tried. Each such note is a defect of the runbook. Fix the document or open an issue, as the [recovery notes](release.md#recovery-and-escalation) say.
3. Answer every question of step 7, the go or no-go list, with the evidence entry that supports it.

**Expected:** the run reaches step 7 without a question that only the author could answer. If it does not, the number of such questions and what they were is the result.

**Send back:** the candidate's run ID and commit, the staged version if one was staged, the evidence table that the [release runbook](release.md#verification) asks for, the list of defects, and the go or no-go answers.

### Signed installers and installing an update

**Closes:** the M54 gate of [the installers specification](../specs/installers-m54.md#gate). A release is called signed only after steps 1 to 4 have each been run, with the version that was released, on a clean machine of the system named, and recorded in the results table. Nothing here has been run yet, and until it has, no release is signed or notarized.

**You need:** a clean machine for each of macOS, Windows, Debian, and Ubuntu, meaning a fresh user account or a reset system on which the game was never installed, and a release made with `GOJE_SIGNING` set to `true` as [the signing guide](../docs/signing.md) describes. Write `NAME` for the game's name and `V` for the released version, such as `goje-beacon` and `0.2.0`. For step 4 you also need the installed previous version and the `goje` executable.

1. **macOS.** Download `NAME-V-darwin-arm64.dmg` in a browser. Open it, drag `NAME.app` to Applications, and open it. Write down every dialog; only the one that macOS shows for a downloaded app that is notarized is expected. Then run these commands in Terminal and send their whole output:

   ```sh
   spctl --assess --type execute -vv /Applications/NAME.app
   codesign -dv --verbose=4 /Applications/NAME.app
   xcrun stapler validate /Applications/NAME.app
   spctl --assess --type open --context context:primary-signature -vv NAME-V-darwin-arm64.dmg
   ```

   The first must say `accepted` and `source=Notarized Developer ID`. The second must show the team identifier you expect and `flags=0x10000(runtime)`. Quit the game, drag `NAME.app` to the Trash, empty it, and write down anything that the game left in `~/Library` that you did not create by playing.
2. **Windows.** Download `NAME-V-windows-amd64-setup.exe` in a browser and run it. Write down the SmartScreen dialog, if one appears, and the publisher line of the installer. Then run these commands in PowerShell, with the install folder that you chose:

   ```powershell
   Get-AuthenticodeSignature .\NAME-V-windows-amd64-setup.exe | Format-List Status, SignerCertificate
   Get-AuthenticodeSignature "$env:LOCALAPPDATA\Programs\NAME\NAME.exe" | Format-List Status, SignerCertificate
   Get-ChildItem HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall | Get-ItemProperty | Where-Object DisplayName -like '*NAME*' | Format-List DisplayName, DisplayVersion, Publisher, UninstallString
   ```

   `Status` must be `Valid` and the signer must be the one the maintainers named. The uninstall entry must exist. Start the game, check that it is listed in **Settings → Apps → Installed apps**, uninstall it there, and run the third command again: it must print nothing, and the install folder must be gone. The generated uninstaller is not signed, so a warning about it is expected and must be written down.
3. **Debian and Ubuntu, each on its own clean machine.** Download `NAME-V-linux-amd64.deb`, compare it with the combined `SHA256SUMS` using `sha256sum -c --ignore-missing SHA256SUMS`, and run:

   ```sh
   sudo apt install ./NAME-V-linux-amd64.deb
   dpkg -L NAME
   dpkg -s NAME | grep -E '^(Version|Depends):'
   ```

   `dpkg -L` must list `/usr/lib/NAME/NAME`, `/usr/bin/NAME`, `/usr/share/applications/NAME.desktop`, and `/usr/share/icons/hicolor/512x512/apps/NAME.png`, and nothing else. `apt` must not need to download any package that the game's own `Depends` does not name, and must print no warning about the file. Start the game from the desktop menu. Then run `sudo apt remove NAME` and `sudo apt purge NAME`, and check that `dpkg -L NAME` reports that the package is not installed and that `/usr/lib/NAME` is gone.
4. **Update, on each of the three systems.** Install the previous version as in steps 1 to 3. Then run `goje update -manifest URL -key KEY.pub -name NAME -current PREVIOUS -file ARCHIVE -o TMP -artifacts URL -install DIR` as [the building guide](../docs/building.md#check-for-updates) shows, where `DIR` is the folder that holds the installed game and `TMP` is an existing empty directory. It must print the new version. Start the game: it must report the new version and show no new warning. Then run the same checks as in the system's step: `codesign -dv --verbose=4` and `spctl --assess --type execute -vv` on macOS, and `Get-AuthenticodeSignature` on the installed `NAME.exe` on Windows. On Linux, run `dpkg -V NAME` and note that the files of an archive update are not the package's; say so in the outcome.

**Expected:** every command above gives the result that its step names, and the gate's items are all met. A warning that is not named here, a status other than `Valid`, `accepted`, or a notarized source, and a game file left behind after removal are defects. Do not call a release signed if any step failed or was skipped.

**Send back:** the released version and its commit, each system and version, the complete output of the commands, every dialog written down in steps 1 and 2, the `.dmg`, `setup.exe`, and `.deb` digests, and for step 4 the previous and the new version.

## The release gate

The first production channel needs all of these results. Each is a row in the RFC's results table, and each closes the registry items named beside it.

| Result | Closes |
| --- | --- |
| The play checklist on Windows x64, Linux, and macOS, each on hardware, from the staged build, with each first-run prompt recorded | G1, G2 |
| The web build in Safari | G3, U6 |
| The web build in Firefox | G3, U6 |
| The web build on a touch phone, with Hero played by touch | G3, U4 |
| The web build as an installed window, offline, and its version change | G3 |
| Hero with a real gamepad on desktop and in the browser | U5 |
| The release runbook followed to the end by a second maintainer, with their questions recorded as defects | G4 |
| The signed disk image on a clean Mac, the signed installer on a clean Windows PC, and the `.deb` on a clean Debian and a clean Ubuntu | M54 gate 1 to 3 |
| The update of an installed previous version with `goje update -install`, on each system | M54 gate 4 |

A result for one system never stands for another. Playwright's Firefox and WebKit runs, and the Linux amd64 container run of `make test-linux-amd64`, are recorded in the RFC and count for what they exercised, but they are not on this list because they are not on the real systems.

## Record a result

The maintainer adds one row to the results table of [RFC 0052](../rfcs/0052-m52-verification-on-real-systems.md) for each procedure that you sent back:

| System and version | Hardware | Date | Commit | What was run | Report | Outcome |
| --- | --- | --- | --- | --- | --- | --- |
| For example, Windows 11 23H2 | Machine, graphics card and driver, pad or phone | YYYY-MM-DD | The full commit hash | The procedure and the release candidate or staged version | The file name, or `sha256:` of the file | One sentence |

Then the maintainer sets the state of each registry item in [gaps.md](../gaps.md) with this rule:

- **Closed**, listing the rows that closed it, when every part of the item's text was exercised on the system it names. G1 needs Windows and Linux. G2 needs the three desktop systems and the staged web ZIPs. G3 needs Safari, Firefox, a touch device, and an installed window. G4 needs the second maintainer's whole run. U4 needs a phone. U5 needs a pad on desktop and in the browser. U6 needs Safari and Firefox, and the text and the multisampling setting looked at in each.
- **Partly**, listing the rows and what remains, when some parts were run and others were not.
- **Accepted**, giving the reason and the gate item above that requires it, when nobody has run it. An accepted item stays on the release gate.

A failure is a result too. A row whose outcome is a defect closes nothing, and the defect is recorded in the registry as its own item with the report.
