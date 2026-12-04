/** @file Select the browser that a smoke drives from the BROWSER environment variable, and name it in its result. */

import { chromium, firefox, webkit } from "playwright";

const types = { chromium, firefox, webkit };

/**
 * Launch the browser that BROWSER names, which is Chromium when it is unset.
 * @returns {Promise<import("playwright").Browser>} The running browser.
 * @throws {Error} The environment variable names no supported browser.
 */
export function launch() {
  const name = process.env.BROWSER || "chromium";
  if (!Object.hasOwn(types, name)) throw new Error(`BROWSER=${name} is unknown; use chromium, firefox, or webkit`);
  return types[name].launch({ timeout: 15_000 });
}

/**
 * @param {import("playwright").Browser} browser - A running browser.
 * @returns {string} Its name and version, for a `passed:` line.
 */
export function label(browser) {
  return `${browser.browserType().name()} ${browser.version()}`;
}

/**
 * Whether the browser is Chromium, the only one with the DevTools protocol.
 * @param {import("playwright").Browser} browser - A running browser.
 * @returns {boolean} True for Chromium.
 */
export function isChromium(browser) {
  return browser.browserType().name() === "chromium";
}

/**
 * Print that a check did not run in this browser, so a skip is never silent.
 * @param {import("playwright").Browser} browser - A running browser.
 * @param {string} check - The check that was skipped.
 * @param {string} reason - Why this browser cannot do it.
 */
export function skip(browser, check, reason) {
  console.log(`SKIP (${label(browser)}): ${check}: ${reason}`);
}
