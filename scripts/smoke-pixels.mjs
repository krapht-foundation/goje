/** @file Compare the pixels a browser draws for rotated, scaled, and mirrored images, scrolling backdrops, particles, shake, flash, and blended clips with a software reference, and measure the cost of drawing a large board and a full particle pool. */

import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { PNG } from "pngjs";

import { isChromium, label, launch } from "./browser.mjs";
import { serveAssets } from "./playground-server.mjs";

const go = process.env.GO ?? "go";
const names = ["transform", "backdrop", "effects", "clip"];
// The compared frames of each scenario, in the order of internal/platform/pixelsmoke's ids.
const steps = [4, 4, 6, 8];
const compared = steps.reduce((sum, n) => sum + n, 0);
// The benchmark frames follow the compared ones: a 100 by 100 board of tiles and a full pool of 8192 particles.
const bench = { "100 by 100 board (10,000 images)": 24, "full pool of 8,192 particles": 25 };
// Each view is a CSS viewport of the logical size and a device pixel ratio, so the canvas has 1 or 2 pixels per logical pixel.
const views = [{ dpr: 1 }, { dpr: 2 }];

const html = `<!doctype html><meta charset="utf-8"><style>
html, body { margin: 0; width: 100%; height: 100%; background: #000; }
#goje { display: block; width: 100%; height: 100%; outline: none; }</style>
<canvas id="goje"></canvas><script src="wasm_exec.js"></script><script>
const go = new Go();
WebAssembly.instantiateStreaming(fetch("pixelsmoke.wasm"), go.importObject).then(r => go.run(r.instance));
</script>`;

/**
 * Build the fixture for the web and serve it.
 * @param {string} directory - Scratch directory for the build.
 * @returns {Promise<import("node:http").Server>} The listening server.
 */
async function serve(directory) {
  const goroot = execFileSync(go, ["env", "GOROOT"], { encoding: "utf8" }).trim();
  execFileSync(go, ["build", "-o", join(directory, "pixelsmoke.wasm"), "./internal/platform/pixelsmoke"],
    { env: { ...process.env, GOOS: "js", GOARCH: "wasm" }, stdio: "inherit" });
  await writeFile(join(directory, "index.html"), html);
  await writeFile(join(directory, "wasm_exec.js"), await readFile(join(goroot, "lib", "wasm", "wasm_exec.js")));
  return serveAssets(0, directory, new Map([
    ["/", ["index.html", "text/html; charset=utf-8"]],
    ["/wasm_exec.js", ["wasm_exec.js", "text/javascript; charset=utf-8"]],
    ["/pixelsmoke.wasm", ["pixelsmoke.wasm", "application/wasm"]],
  ]));
}

/**
 * Read the id strip of a frame: a lit first cell, then the id's bits, in 4 by 4 logical pixel cells.
 * @param {PNG} png - A canvas screenshot of 320 by 200 logical pixels.
 * @returns {number} The id, or -1 when the strip's first cell is not lit.
 */
function frameID({ data, width }) {
  const scale = width / 320;
  const lit = cell => {
    const o = ((2 * scale) * width + (4 * cell + 2) * scale) * 4;
    return data[o] > 200 && data[o + 1] > 200 && data[o + 2] > 200;
  };
  if (!lit(0)) return -1;
  let id = 0;
  for (let bit = 0; bit < 5; bit++) if (lit(bit + 1)) id |= 1 << bit;
  return id;
}

/**
 * Show a frame and wait until the canvas shows it.
 * @param {import("playwright").Page} page - The fixture page.
 * @param {number} id - The frame to show.
 * @returns {Promise<PNG>} A screenshot of the canvas with that frame on it.
 */
async function show(page, id) {
  await page.evaluate(next => { location.hash = `#${next}`; }, id);
  const deadline = Date.now() + 8_000;
  let png;
  do {
    png = PNG.sync.read(await page.locator("#goje").screenshot({ timeout: 3_000 }));
  } while (frameID(png) !== id && Date.now() < deadline);
  assert.equal(frameID(png), id, `the page never showed frame ${id}`);
  return png;
}

/**
 * Compare every frame with the reference, with the Go tool that holds both the reference and its tolerance.
 * @param {import("playwright").Browser} browser - The running browser.
 * @param {string} url - The fixture's URL.
 * @param {string} tool - Path of the native pixelsmoke binary.
 * @param {string} directory - Scratch directory for screenshots.
 * @returns {Promise<string[]>} The frames that differ, with the tool's account of each.
 */
async function pixels(browser, url, tool, directory) {
  const failures = [];
  for (const { dpr } of views) {
    const page = await browser.newPage({ viewport: { width: 320, height: 200 }, deviceScaleFactor: dpr });
    try {
      await page.goto(`${url}#0`, { timeout: 15_000 });
      for (let id = 0; id < compared; id++) {
        const png = await show(page, id);
        assert.equal(png.width, 320 * dpr, `canvas is ${png.width} pixels wide at ${dpr}x`);
        const file = join(directory, `frame-${id}-x${dpr}.png`);
        await writeFile(file, PNG.sync.write(png));
        try {
          execFileSync(tool, ["-compare", file, String(id), String(dpr)], { encoding: "utf8", stdio: "pipe" });
        } catch (error) {
          const scenario = names[steps.reduce((acc, n, i) => (acc.id >= n ? { id: acc.id - n, at: i + 1 } : acc), { id, at: 0 }).at];
          failures.push(`frame ${id} (${scenario}) at ${dpr}x: ${error.stdout.trim()}`);
        }
      }
    } finally {
      await page.close();
    }
  }
  return failures;
}

/**
 * Measure what the page spends on a frame of the large board and of the full pool. The only numbers are the
 * draw calls the page submitted and the time its frame callback ran on the CPU; the GPU's time is not observable here.
 * @param {import("playwright").Browser} browser - The running browser; only Chromium counts draw calls this way.
 * @param {string} url - The fixture's URL.
 * @returns {Promise<string[]>} One line per benchmark frame.
 */
async function measure(browser, url) {
  const lines = [];
  for (const [name, id] of Object.entries(bench)) {
    const page = await browser.newPage({ viewport: { width: 320, height: 200 } });
    try {
      await page.addInitScript(() => {
        const probe = { draws: 0, ms: [] };
        window.pixelProbe = probe;
        for (const call of ["drawArrays", "drawElements", "drawArraysInstanced", "drawElementsInstanced"]) {
          const original = WebGL2RenderingContext.prototype[call];
          WebGL2RenderingContext.prototype[call] = function (...args) {
            probe.draws++;
            return original.apply(this, args);
          };
        }
        const frame = window.requestAnimationFrame.bind(window);
        window.requestAnimationFrame = callback => frame(time => {
          const start = performance.now();
          const draws = probe.draws;
          callback(time);
          // The host draws on some callbacks only, so count the ones that submitted a frame.
          if (probe.draws > draws) probe.ms.push(performance.now() - start);
        });
      });
      await page.goto(`${url}#${id}`, { timeout: 15_000 });
      // The pool fills over its first frames and the board scrolls, so wait for warm-up, then count a fixed number of frames.
      await page.waitForFunction(() => window.pixelProbe.ms.length >= 30);
      const before = await page.evaluate(() => ({ draws: window.pixelProbe.draws, frames: window.pixelProbe.ms.length }));
      await page.waitForFunction(count => window.pixelProbe.ms.length >= count, before.frames + 120);
      const after = await page.evaluate(() => ({ draws: window.pixelProbe.draws, ms: window.pixelProbe.ms }));
      const frames = after.ms.length - before.frames;
      assert.ok(after.draws > before.draws, `${name}: no draw call was seen`);
      const spent = after.ms.slice(before.frames).sort((a, b) => a - b);
      const mean = spent.reduce((sum, ms) => sum + ms, 0) / spent.length;
      lines.push(`${name}: ${((after.draws - before.draws) / frames).toFixed(1)} draw calls per drawn frame, frame callback ` +
        `${mean.toFixed(2)} ms mean, ${spent[Math.floor(spent.length * 0.95)].toFixed(2)} ms p95 on the CPU over ${frames} drawn frames (not GPU time)`);
    } finally {
      await page.close();
    }
  }
  return lines;
}

const directory = await mkdtemp(join(tmpdir(), "goje-pixels-"));
const server = await serve(directory);
const browser = await launch();
try {
  const tool = join(directory, "pixelsmoke");
  execFileSync(go, ["build", "-o", tool, "./internal/platform/pixelsmoke"], { stdio: "inherit" });
  const url = `http://127.0.0.1:${server.address().port}/`;
  assert.deepEqual(await pixels(browser, url, tool, directory), []);
  console.log(`passed (${label(browser)}): ${compared} frames of rotated, scaled, and mirrored images, parallax backdrops, particles, shake, flash, and blended clips match the reference at 1 and 2 canvas pixels per logical pixel`);
  if (isChromium(browser)) {
    for (const line of await measure(browser, url)) console.log(`measured (${label(browser)}) ${line}`);
  }
} finally {
  await browser.close();
  server.close();
  await rm(directory, { recursive: true, force: true });
}
