/** @file Check in a real browser that a transparent cell of a packed image never shows its neighbor, at whole and fractional canvas scales. */

import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { PNG } from "pngjs";

import { label, launch } from "./browser.mjs";
import { serveAssets } from "./playground-server.mjs";

const logical = { width: 320, height: 200 };
// Each entry is a CSS viewport and a device pixel ratio. Their ratios of canvas pixels to logical
// pixels include whole numbers, which have always been clean, and fractions such as 2.5.
const views = [
  { width: 320, height: 200, dpr: 1 },
  { width: 640, height: 400, dpr: 1 },
  { width: 800, height: 500, dpr: 1 },
  { width: 480, height: 300, dpr: 1 },
  { width: 1000, height: 625, dpr: 1 },
  { width: 640, height: 400, dpr: 1.25 },
  { width: 640, height: 400, dpr: 1.5 },
  { width: 400, height: 250, dpr: 2.5 },
  { width: 777, height: 500, dpr: 1 },
];

const html = `<!doctype html><meta charset="utf-8"><style>
html, body { margin: 0; width: 100%; height: 100%; background: #000; }
#goje { display: block; width: 100%; height: 100%; outline: none; }</style>
<canvas id="goje"></canvas><script src="wasm_exec.js"></script><script>
const go = new Go();
WebAssembly.instantiateStreaming(fetch("atlassmoke.wasm"), go.importObject).then(r => go.run(r.instance));
</script>`;

/**
 * Build the fixture and serve it.
 * @param {string} directory - Scratch directory for the build.
 * @returns {Promise<import("node:http").Server>} The listening server.
 */
async function serve(directory) {
  const goroot = execFileSync(process.env.GO ?? "go", ["env", "GOROOT"], { encoding: "utf8" }).trim();
  execFileSync(process.env.GO ?? "go", ["build", "-o", join(directory, "atlassmoke.wasm"), "./internal/platform/atlassmoke"],
    { env: { ...process.env, GOOS: "js", GOARCH: "wasm" }, stdio: "inherit" });
  await writeFile(join(directory, "index.html"), html);
  await writeFile(join(directory, "wasm_exec.js"), await readFile(join(goroot, "lib", "wasm", "wasm_exec.js")));
  return serveAssets(0, directory, new Map([
    ["/", ["index.html", "text/html; charset=utf-8"]],
    ["/wasm_exec.js", ["wasm_exec.js", "text/javascript; charset=utf-8"]],
    ["/atlassmoke.wasm", ["atlassmoke.wasm", "application/wasm"]],
  ]));
}

/**
 * Count the lit pixels of a frame outside its marker square.
 * @param {PNG} png - A canvas screenshot.
 * @returns {{ marker: boolean, lit: number, first: string }} Whether the marker shows, how many other pixels are lit, and where the first is.
 */
function inspect({ data, width, height }) {
  // Everything that is drawn but the marker is transparent, so any lit pixel outside the marker is a bleed.
  const scale = Math.min(width / logical.width, height / logical.height);
  const left = (width - logical.width * scale) / 2, top = (height - logical.height * scale) / 2;
  const mx = left + (logical.width - 6) * scale, my = top + (logical.height - 6) * scale;
  let lit = 0, first = "", marker = false;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const o = (y * width + x) * 4;
      if (data[o] + data[o + 1] + data[o + 2] === 0) continue;
      if (x >= mx - 1 && y >= my - 1) {
        marker ||= data[o] === 255 && data[o + 1] === 255;
        continue;
      }
      if (lit++ === 0) first = `(${x}, ${y}) = ${Array.from(data.subarray(o, o + 3))}`;
    }
  }
  return { marker, lit, first };
}

const directory = await mkdtemp(join(tmpdir(), "goje-atlas-"));
const server = await serve(directory);
const browser = await launch();
try {
  const failures = [];
  const url = `http://127.0.0.1:${server.address().port}/`;
  for (const { width, height, dpr } of views) {
    const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: dpr });
    try {
      await page.goto(url, { timeout: 15_000 });
      const canvas = page.locator("#goje");
      const deadline = Date.now() + 8_000;
      let result;
      do {
        result = inspect(PNG.sync.read(await canvas.screenshot({ timeout: 3_000 })));
      } while (!result.marker && Date.now() < deadline);
      assert.ok(result.marker, `${width}x${height} at ${dpr}x: no frame was presented`);
      // The host learns the scale of a frame from the one before it, so look at a later frame too.
      await page.waitForTimeout(250);
      const later = inspect(PNG.sync.read(await canvas.screenshot({ timeout: 3_000 })));
      for (const { lit, first } of [result, later]) {
        if (lit > 0) failures.push(`${width}x${height} at ${dpr}x: ${lit} pixels of transparent cells are lit, the first at ${first}`);
      }
    } finally {
      await page.close();
    }
  }
  assert.deepEqual(failures, []);
  console.log(`passed (${label(browser)}): transparent atlas cells stay clear at ${views.length} canvas scales`);
} finally {
  await browser.close();
  server.close();
  await rm(directory, { recursive: true, force: true });
}
