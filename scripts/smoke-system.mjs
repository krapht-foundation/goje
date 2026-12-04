/** @file Drive the system report page with a synthetic gamepad, touch, and keys, and validate the saved and copied reports. */

import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { promisify } from "node:util";

import { isChromium, label, launch, skip } from "./browser.mjs";
import { servePlayground } from "./playground-server.mjs";

/**
 * Fail unless the value is an object with exactly the given keys.
 * @param {unknown} value - The object to check.
 * @param {string[]} keys - The keys it must have, in any order.
 * @param {string} where - Its path, for the message.
 * @returns {Record<string, any>} The object.
 */
function shape(value, keys, where) {
  assert.ok(value && typeof value === "object" && !Array.isArray(value), `${where} is not an object`);
  assert.deepEqual(Object.keys(value).sort(), [...keys].sort(), `${where} has the wrong keys`);
  return /** @type {Record<string, any>} */ (value);
}

/**
 * Check a web report against the schema of specs/verification-m52.md, which cmd/syscheck shares.
 * A null group or field must have an entry in errors.
 * @param {unknown} report - The parsed report.
 */
function validate(report) {
  const r = shape(report, ["schema", "version", "time", "kind", "system", "graphics", "audio", "input", "observed", "errors"], "report");
  assert.equal(r.schema, "goje-system-report");
  assert.equal(r.version, 1);
  assert.equal(r.kind, "web");
  assert.match(r.time, /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z$/);
  for (const [key, reason] of Object.entries(shape(r.errors, Object.keys(r.errors), "errors"))) {
    assert.equal(typeof reason, "string", `errors.${key}`);
  }
  /** @param {string} key @param {string[]} keys @param {Record<string, any> | null} group */
  const group = (key, keys, group) => {
    if (group === null) return assert.ok(r.errors[key], `${key} is null without an error`);
    const g = shape(group, keys, key);
    for (const field of keys) if (g[field] === null) assert.ok(r.errors[`${key}.${field}`], `${key}.${field} is null without an error`);
  };
  const s = shape(r.system, ["userAgent", "platform", "language", "devicePixelRatio", "screen", "window", "displayMode", "online", "serviceWorker"], "system");
  group("system", Object.keys(s), s);
  shape(s.screen, ["width", "height"], "system.screen");
  shape(s.window, ["width", "height"], "system.window");
  shape(s.serviceWorker, ["supported", "controlled", "scope"], "system.serviceWorker");
  assert.ok(["browser", "standalone", "minimal-ui", "fullscreen"].includes(s.displayMode));
  group("graphics", ["webglVersion", "vendor", "renderer", "samples", "samplesNoAntialias", "maxTextureSize", "canvasReadback"], r.graphics);
  group("audio", ["state", "sampleRate", "baseLatency", "startedWithoutGesture"], r.audio);
  const input = shape(r.input, ["maxTouchPoints", "pointerTypes", "gamepads"], "input");
  for (const p of input.gamepads) shape(p, ["index", "id", "mapping", "buttons", "axes"], "input.gamepads[]");
  const o = shape(r.observed, ["gamepads", "touch", "keys"], "observed");
  for (const p of o.gamepads) {
    shape(p, ["index", "id", "buttons", "axes"], "observed.gamepads[]");
    for (const e of [...p.buttons, ...p.axes]) shape(e, ["index", "min", "max"], "observed.gamepads[] extreme");
  }
  shape(o.touch, ["maxPoints", "taps"], "observed.touch");
  for (const t of o.touch.taps) shape(t, ["x", "y"], "observed.touch.taps[]");
  assert.ok(o.keys.every(k => typeof k === "string"));
}

/** Install a fake Gamepad API before the page's scripts run, as scripts/smoke-input.mjs does. */
function fakeGamepads() {
  window.gojePads = [null, null, null, null];
  window.gojePad = (pressed, axes) => ({
    id: "Goje smoke pad", index: 0, connected: true, mapping: "standard", timestamp: 0, axes,
    buttons: Array.from({ length: 17 }, (_, i) => ({ pressed: pressed.includes(i), touched: false, value: pressed.includes(i) ? 1 : 0 })),
  });
  Object.defineProperty(Navigator.prototype, "getGamepads", { configurable: true, value: () => window.gojePads });
}

if (process.argv.length > 3) throw new Error("Usage: node scripts/smoke-system.mjs [WEB_DIR]");
const server = await servePlayground(0, process.argv[2]);
let passedBy = "";
try {
  const browser = await launch();
  try {
    const context = await browser.newContext({ viewport: { width: 800, height: 900 }, hasTouch: true, acceptDownloads: true });
    const clipboard = isChromium(browser);
    if (clipboard) await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await context.addInitScript(fakeGamepads);
    const page = await context.newPage();
    page.setDefaultTimeout(5_000);
    const errors = [];
    page.on("pageerror", error => errors.push(error));
    await page.goto(`http://127.0.0.1:${server.address().port}/system.html`, { timeout: 15_000 });
    await page.waitForFunction(() => document.querySelector("#report").textContent.startsWith("{"));

    // The gamepad: south and D-pad up pressed with the left stick up, then released.
    const pads = page.locator("#gamepads");
    await page.evaluate(() => { window.gojePads = [window.gojePad([], [0, 0, 0, 0]), null, null, null]; });
    await pads.getByText("Goje smoke pad").waitFor();
    await page.evaluate(() => { window.gojePads = [window.gojePad([0, 12], [0, -1, 0, 0.5]), null, null, null]; });
    await page.waitForFunction(() => document.querySelector("#gamepads").textContent.includes("buttons pressed: 0 12"));
    assert.match(await pads.textContent(), /axes: 0:0\.00 1:-1\.00 2:0\.00 3:0\.50/);
    await page.evaluate(() => { window.gojePads = [window.gojePad([], [0, 0, 0, 0]), null, null, null]; });
    await page.waitForFunction(() => document.querySelector("#gamepads").textContent.includes("buttons pressed: none"));

    // The keyboard.
    await page.keyboard.press("KeyW");
    await page.keyboard.press("Space");
    await page.getByText("Last key: Space").waitFor();

    // Touch: two fingers, then both lift. Only Chromium lets Playwright send raw touch points.
    let taps = 0;
    if (isChromium(browser)) {
      const box = await page.locator("#pad").boundingBox();
      const at = (fx, fy, id) => ({ x: box.x + box.width * fx, y: box.y + box.height * fy, id });
      const cdp = await context.newCDPSession(page);
      await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [at(0.25, 0.5, 0)] });
      await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [at(0.25, 0.5, 0), at(0.75, 0.25, 1)] });
      await page.getByText(/^Touch points: 2/).waitFor();
      await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
      await page.getByText(/^Touch points: 0/).waitFor();
      taps = 2;
    } else {
      skip(browser, "multi-touch", "Playwright injects raw touch points only through the Chromium DevTools protocol");
    }

    // Save: the downloaded file validates and holds what was done.
    const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Save" }).click()]);
    assert.match(download.suggestedFilename(), /^goje-system-web-.+\.json$/);
    const saved = JSON.parse(await readFile(await download.path(), "utf8"));
    /** @param {any} report */
    const check = report => {
      validate(report);
      const pad = report.observed.gamepads.find(p => p.id === "Goje smoke pad");
      assert.ok(pad, "observed lacks the synthetic gamepad");
      assert.deepEqual(pad.buttons, [{ index: 0, min: 0, max: 1 }, { index: 12, min: 0, max: 1 }]);
      assert.deepEqual(pad.axes, [{ index: 1, min: -1, max: 0 }, { index: 3, min: 0, max: 0.5 }]);
      assert.deepEqual(report.input.gamepads, [{ index: 0, id: "Goje smoke pad", mapping: "standard", buttons: 17, axes: 4 }]);
      assert.deepEqual(report.observed.keys, ["KeyW", "Space"]);
      assert.equal(report.observed.touch.taps.length, taps);
      if (taps) {
        assert.equal(report.observed.touch.maxPoints, 2);
        assert.ok(report.input.pointerTypes.includes("touch"));
        for (const [i, [x, y]] of [[0.25, 0.5], [0.75, 0.25]].entries()) {
          assert.ok(Math.abs(report.observed.touch.taps[i].x - x) < 0.02 && Math.abs(report.observed.touch.taps[i].y - y) < 0.02);
        }
      }
    };
    check(saved);

    // Copy: the clipboard holds the same kind of report.
    if (clipboard) {
      await page.getByRole("button", { name: "Copy" }).click();
      await page.getByText("Copied.").waitFor();
      check(JSON.parse(await page.evaluate(() => navigator.clipboard.readText())));
    } else {
      skip(browser, "copy to the clipboard", "Playwright grants clipboard permissions only in Chromium");
    }

    assert.deepEqual(errors, []);
    const g = saved.graphics;
    passedBy = `${label(browser)}; WebGL ${g?.webglVersion} ${g?.vendor} / ${g?.renderer}, samples ${g?.samples} (${g?.samplesNoAntialias} without antialias), ` +
      `audio ${saved.audio?.state}, null facts: ${Object.keys(saved.errors).join(", ") || "none"}`;
  } finally {
    await browser.close();
  }
} finally {
  await promisify(server.close.bind(server))();
}
console.log(`passed: System smoke: the page showed and reported a gamepad, keys, and (in Chromium) touch in ${passedBy}.`);
