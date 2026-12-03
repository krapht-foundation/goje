/**
 * @file Author the terrace level from a bare 9 x 6 floor in the Level Builder in Chromium, with the Ground and
 * Layers panels, and check that the export is byte for byte the shipped terrace.
 *
 * Usage: node scripts/smoke-terrace-author.mjs [EXPORT_PATH]
 *
 * EXPORT_PATH, when given, receives the export so a build can play what the editor authored.
 */

import assert from "node:assert/strict";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

import { chromium } from "playwright";

import { serveLevelEditor } from "./level-editor-server.mjs";

const terrace = await readFile(fileURLToPath(new URL("../cmd/playground/levels/terrace.json", import.meta.url)), "utf8");
if (process.argv.length > 3) throw new Error("Usage: node scripts/smoke-terrace-author.mjs [EXPORT_PATH]");
const output = process.argv[2];

/** The six surfaces in the shipped order: layer, kind, x, y, w, h, low, high, one-way. */
const surfaces = [
  ["ramp", "ramp_pos_x", 2, 0, 3, 2, 0, 24, false],
  ["landing", "flat", 5, 0, 1, 2, 24, 24, false],
  ["stair", "flat", 2, 3, 1, 2, 8, 8, false],
  ["stair", "flat", 3, 3, 1, 2, 16, 16, false],
  ["stair", "flat", 4, 3, 1, 2, 24, 24, false],
  ["ledge", "flat", 6, 3, 2, 2, 40, 40, true],
];

const floor = Array(6).fill(`    "${".".repeat(9)}"`).join(",\n");
const bare = `{\n  "version": 1,\n  "rows": [\n${floor}\n  ],\n  "placements": []\n}\n`;

const server = await serveLevelEditor(0);
const directory = await mkdtemp(join(tmpdir(), "goje-terrace-author-"));
try {
  const start = join(directory, "bare.json");
  await writeFile(start, bare);
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    const page = await browser.newPage({ viewport: { width: 1200, height: 900 }, deviceScaleFactor: 1 });
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    page.on("console", message => message.type() === "error" && errors.push(message.text()));
    await page.goto(`http://127.0.0.1:${server.address().port}/`, { timeout: 15_000 });

    const [chooser] = await Promise.all([page.waitForEvent("filechooser", { timeout: 5_000 }), page.locator('label[for="open"]').click()]);
    await chooser.setFiles(start);
    await page.waitForFunction(() => document.querySelector("#status").textContent.startsWith("Opened"), null, { timeout: 8_000 });

    let layer = "";
    for (const [name, kind, x, y, w, h, low, high, oneWay] of surfaces) {
      if (name !== layer) {
        // Adding a layer makes it the active layer, which the Ground panel's Layer field follows.
        layer = name;
        await page.locator("#layer-name").fill(name);
        await page.locator("#layer-add").click();
        assert.equal(await page.locator("#ground-layer").inputValue(), name);
      }
      await page.locator("#ground-kind").selectOption(kind);
      await page.locator("#ground-low").fill(String(low));
      if (kind !== "flat") await page.locator("#ground-high").fill(String(high));
      await page.locator("#ground-oneway").setChecked(oneWay);
      for (const [field, value] of [["x", x], ["y", y], ["w", w], ["h", h]]) await page.locator(`#ground-${field}`).fill(String(value));
      await page.locator("#ground-add").click();
    }

    const [download] = await Promise.all([page.waitForEvent("download", { timeout: 5_000 }), page.locator("#export").click()]);
    const exported = await readFile(await download.path(), "utf8");
    assert.equal(exported, terrace, "the authored terrace must be the shipped terrace");
    assert.deepEqual(errors, []);
    if (output !== undefined) await writeFile(output, exported);
    console.log("Terrace authoring smoke passed");
  } finally {
    await browser.close();
  }
} finally {
  await rm(directory, { recursive: true, force: true });
  await promisify(server.close.bind(server))();
}
