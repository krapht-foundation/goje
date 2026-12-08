/**
 * @file Compare the Go mixer with the browser host's Web Audio graphs in Chromium.
 *
 * `go run ./cmd/mixerref` prints a fixed script of overlapping sound requests and
 * one of music requests, one of marked and unmarked cues over music under a ducking
 * rule, and what `audio.Mixer` renders for each. This script renders the same requests
 * offline in Chromium and requires each to agree within 2% RMS. The graphs mirror
 * `webAudio.start` in internal/platform/browser/audio_js.go,
 * `webMusic` in internal/platform/browser/music_js.go, and `webDuck` in
 * internal/platform/browser/duck_js.go; keep them in step.
 */

import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

import { chromium } from "playwright";

/**
 * Render a request script with one buffer source → gain → stereo panner per voice.
 * Runs in the page.
 * @param {{sampleRate: number, frames: number, clips: number[][],
 *   requests: {frame: number, cue: number, gain: number, pan: number}[]}} script - Requests and clips.
 * @returns {Promise<number[]>} Interleaved stereo frames, left first.
 */
async function renderWebAudio({ sampleRate, frames, clips, requests }) {
  const context = new OfflineAudioContext({ numberOfChannels: 2, length: frames, sampleRate });
  // The host converts 16-bit PCM the same way before creating its buffers.
  const buffers = clips.map(samples => {
    const buffer = new AudioBuffer({ length: samples.length, numberOfChannels: 1, sampleRate });
    buffer.copyToChannel(Float32Array.from(samples, sample => sample / 32768), 0);
    return buffer;
  });
  for (const { frame, cue, gain: level, pan } of requests) {
    const source = context.createBufferSource();
    source.buffer = buffers[cue];
    const gain = context.createGain();
    gain.gain.value = level;
    const panner = context.createStereoPanner();
    panner.pan.value = pan;
    source.connect(gain);
    gain.connect(panner);
    panner.connect(context.destination);
    source.start(frame / sampleRate);
  }
  const rendered = await context.startRendering();
  const left = rendered.getChannelData(0);
  const right = rendered.getChannelData(1);
  return Array.from({ length: 2 * frames }, (_, i) => (i & 1 ? right : left)[i >> 1]);
}

/**
 * The track helpers of the browser host's `webTrack`, `newTrack`, and `ramp`, which the music and
 * ambience voices share: a looping buffer source → gain → `out` per track and linear gain ramps.
 * Runs in the page.
 * @param {OfflineAudioContext} context - The context to build nodes in.
 * @param {AudioBuffer[]} buffers - The tracks.
 * @param {AudioNode} out - Where every track's gain node connects.
 * @returns {{none: Function, schedule: Function, ramp: Function, newTrack: Function}} The helpers.
 */
function trackKit(context, buffers, out) {
  const none = () => ({ source: null, gain: null, track: -1, from: 0, to: 0, start: 0, stop: 0 });
  // The host cancels from `at` in a context that has already rendered everything before it. An
  // offline context renders after the whole script is built, so a ramp that a later request cuts
  // short must keep its past: cancelAndHoldAtTime ends it at `at` instead of dropping it.
  const schedule = (t, from, to, at, fade) => {
    t.gain.gain.cancelAndHoldAtTime(at);
    if (fade > 0) {
      t.gain.gain.setValueAtTime(from, at);
      t.gain.gain.linearRampToValueAtTime(to, at + fade);
    } else {
      t.gain.gain.setValueAtTime(to, at);
    }
    Object.assign(t, { from, to, start: at, stop: at + fade });
  };
  const ramp = (t, target, now, fade) => {
    let from = t.to;
    if (now <= t.start) from = t.from;
    else if (now < t.stop) from = t.from + (t.to - t.from) * (now - t.start) / (t.stop - t.start);
    schedule(t, from, target, now, fade);
  };
  const newTrack = (track, gain, at, fade) => {
    const source = context.createBufferSource();
    source.buffer = buffers[track];
    source.loop = true;
    const t = { ...none(), source, gain: context.createGain(), track };
    schedule(t, 0, gain, at, fade);
    source.connect(t.gain);
    t.gain.connect(out);
    source.start(at);
    return t;
  };
  return { none, schedule, ramp, newTrack };
}

/**
 * Render a music script with the browser host's scheduling: a looping buffer source →
 * gain → destination per track, linear gain ramps, and a replacement that starts when
 * the current track's fade out ends. Runs in the page.
 * @param {{sampleRate: number, music: {frames: number, tracks: number[][],
 *   requests: {frame: number, kind: string, track: number, gain: number, fadeMS: number}[]}}} script - Music script.
 * @returns {Promise<number[]>} Interleaved stereo frames, left first.
 */
async function renderMusic({ sampleRate, music: { frames, tracks, requests } }) {
  const context = new OfflineAudioContext({ numberOfChannels: 2, length: frames, sampleRate });
  const buffers = tracks.map(samples => {
    const buffer = new AudioBuffer({ length: samples.length, numberOfChannels: 1, sampleRate });
    buffer.copyToChannel(Float32Array.from(samples, sample => sample / 32768), 0);
    return buffer;
  });
  const { none, ramp, schedule, newTrack } = trackKit(context, buffers, context.destination);
  // An offline context cannot stop a node in the past, so ended tracks stop at their switch time.
  const end = (t, at) => t.source?.stop(at);
  const m = { current: none(), next: none(), stopping: false, switchAt: 0 };
  const settle = now => {
    if (!(m.stopping || m.next.source) || now < m.switchAt) return;
    end(m.current, m.switchAt);
    Object.assign(m, { current: m.next, next: none(), stopping: false });
  };
  for (const { frame, kind, track, gain, fadeMS } of requests) {
    const now = frame / sampleRate;
    const fade = fadeMS / 1000;
    settle(now);
    if (kind === "play") {
      if (!m.current.source) {
        m.current = newTrack(track, gain, now, fade);
      } else if (m.current.track === track && !m.stopping) {
        end(m.next, now);
        m.next = none();
        ramp(m.current, gain, now, fade);
      } else {
        end(m.next, now);
        ramp(m.current, 0, now, fade);
        Object.assign(m, { stopping: false, switchAt: now + fade });
        m.next = newTrack(track, gain, m.switchAt, fade);
      }
    } else if (kind === "stop") {
      if (!m.current.source) continue;
      end(m.next, now);
      m.next = none();
      ramp(m.current, 0, now, fade);
      Object.assign(m, { stopping: true, switchAt: now + fade });
    } else if (m.current.source && !m.stopping) {
      if (m.next.source) schedule(m.next, 0, gain, m.next.start, m.next.stop - m.next.start);
      else ramp(m.current, gain, now, fade);
    }
  }
  settle(frames / sampleRate);
  const rendered = await context.startRendering();
  const left = rendered.getChannelData(0);
  const right = rendered.getChannelData(1);
  return Array.from({ length: 2 * frames }, (_, i) => (i & 1 ? right : left)[i >> 1]);
}

/**
 * Render an ambience script with the browser host's `webAmbience`: a looping source → gain →
 * destination per track beside a music track, a replacement that starts at once while the current
 * track ramps out and is released when its ramp ends, and a track that is still fading out when
 * another replacement arrives stopped at once. Runs in the page.
 * @param {{sampleRate: number, ambience: {frames: number, tracks: number[][], music: number, musicGain: number,
 *   requests: {frame: number, kind: string, track: number, gain: number, fadeMS: number}[]}}} script - Ambience script.
 * @returns {Promise<number[]>} Interleaved stereo frames, left first.
 */
async function renderAmbience({ sampleRate, ambience: { frames, tracks, music, musicGain, requests } }) {
  const context = new OfflineAudioContext({ numberOfChannels: 2, length: frames, sampleRate });
  const buffers = tracks.map(samples => {
    const buffer = new AudioBuffer({ length: samples.length, numberOfChannels: 1, sampleRate });
    buffer.copyToChannel(Float32Array.from(samples, sample => sample / 32768), 0);
    return buffer;
  });
  const { none, ramp, newTrack } = trackKit(context, buffers, context.destination);
  const beside = context.createBufferSource();
  beside.buffer = buffers[music];
  beside.loop = true;
  const level = context.createGain();
  level.gain.value = musicGain;
  beside.connect(level);
  level.connect(context.destination);
  beside.start(0);
  // An offline context cannot stop a node in the past, so ended tracks stop at their end time.
  const end = (t, at) => t.source?.stop(at);
  const m = { current: none(), old: none(), stopping: false, stopAt: 0, oldAt: 0 };
  const settle = now => {
    if (now >= m.oldAt) {
      end(m.old, m.oldAt);
      m.old = none(); // A second stop would move the first one, as the host's end clears its track.
    }
    if (m.stopping && now >= m.stopAt) {
      end(m.current, m.stopAt);
      m.current = none();
      m.stopping = false;
    }
  };
  for (const { frame, kind, track, gain, fadeMS } of requests) {
    const now = frame / sampleRate;
    const fade = fadeMS / 1000;
    settle(now);
    if (kind === "play") {
      const replace = m.current.source && !(m.current.track === track && !m.stopping);
      if (m.current.source && !replace) {
        ramp(m.current, gain, now, fade);
        continue;
      }
      if (replace) {
        end(m.old, now);
        m.old = m.current;
        m.oldAt = now + fade;
        ramp(m.old, 0, now, fade);
      }
      m.stopping = false;
      m.current = newTrack(track, gain, now, fade);
    } else if (kind === "stop") {
      if (!m.current.source) continue;
      ramp(m.current, 0, now, fade);
      Object.assign(m, { stopping: true, stopAt: now + fade });
    } else if (m.current.source && !m.stopping) {
      ramp(m.current, gain, now, fade);
    }
  }
  settle(frames / sampleRate);
  const rendered = await context.startRendering();
  const left = rendered.getChannelData(0);
  const right = rendered.getChannelData(1);
  return Array.from({ length: 2 * frames }, (_, i) => (i & 1 ? right : left)[i >> 1]);
}

/**
 * Render a ducking script with the browser host's graph: a looping music source → gain → duck
 * node → destination, and one source → gain → stereo panner → destination per cue. A marked cue
 * schedules the duck node as `webDuck` does. Runs in the page.
 * @param {{sampleRate: number, ducking: {frames: number, track: number[], clips: number[][],
 *   amount: number, attackMS: number, releaseMS: number,
 *   requests: {frame: number, cue: number, gain: number, pan: number, duck: boolean}[]}}} script - Ducking script.
 * @returns {Promise<number[]>} Interleaved stereo frames, left first.
 */
async function renderDucking({ sampleRate, ducking: { frames, track, clips, amount, attackMS, releaseMS, requests } }) {
  const context = new OfflineAudioContext({ numberOfChannels: 2, length: frames, sampleRate });
  const buffer = samples => {
    const b = new AudioBuffer({ length: samples.length, numberOfChannels: 1, sampleRate });
    b.copyToChannel(Float32Array.from(samples, sample => sample / 32768), 0);
    return b;
  };
  const duckNode = context.createGain();
  duckNode.connect(context.destination);
  const musicGain = context.createGain();
  musicGain.gain.value = 0.8;
  const music = context.createBufferSource();
  music.buffer = buffer(track);
  music.loop = true;
  music.connect(musicGain);
  musicGain.connect(duckNode);
  music.start(0);

  const attack = attackMS / 1000;
  const release = releaseMS / 1000;
  const at = ({ from, to, start, stop }, t) => (t <= start ? from : t >= stop ? to : from + (to - from) * (t - start) / (stop - start));
  const state = { end: 0, fall: { from: 1, to: 1, start: 0, stop: 0 }, rise: { from: 1, to: 1, start: Infinity, stop: Infinity } };
  const value = t => (t >= state.rise.start ? at(state.rise, t) : at(state.fall, t));
  const param = duckNode.gain;
  const play = ({ from, to, start, stop }) => {
    if (stop > start) param.linearRampToValueAtTime(to, stop);
    else if (to !== from) param.setValueAtTime(to, start);
  };
  const duck = (t, length) => {
    if (amount === 1) return;
    const end = Math.max(state.end, t + length);
    const current = value(t);
    if (current === amount && end === state.end) return;
    state.end = end;
    state.fall = { from: current, to: amount, start: t, stop: t + Math.max(0, attack * (current - amount) / (1 - amount)) };
    const held = at(state.fall, end);
    if (state.fall.stop > end) state.fall = { from: current, to: held, start: t, stop: end };
    param.cancelScheduledValues(t);
    param.setValueAtTime(current, t);
    play(state.fall);
    state.rise = { from: held, to: 1, start: end, stop: end + release * (1 - held) / (1 - amount) };
    param.setValueAtTime(held, end);
    play(state.rise);
  };
  const buffers = clips.map(buffer);
  for (const { frame, cue, gain: level, pan, duck: marked } of requests) {
    const source = context.createBufferSource();
    source.buffer = buffers[cue];
    const gain = context.createGain();
    gain.gain.value = level;
    const panner = context.createStereoPanner();
    panner.pan.value = pan;
    source.connect(gain);
    gain.connect(panner);
    panner.connect(context.destination);
    const t = frame / sampleRate;
    source.start(t);
    if (marked) duck(t, source.buffer.duration);
  }
  const rendered = await context.startRendering();
  const left = rendered.getChannelData(0);
  const right = rendered.getChannelData(1);
  return Array.from({ length: 2 * frames }, (_, i) => (i & 1 ? right : left)[i >> 1]);
}

/**
 * Relative RMS error of rendered output against a reference.
 * @param {number[]} actual - Interleaved frames to check.
 * @param {number[]} expected - Interleaved reference frames.
 * @returns {number} RMS of the difference divided by the RMS of the reference.
 */
function relativeError(actual, expected) {
  let error = 0;
  let level = 0;
  for (let i = 0; i < expected.length; i++) {
    error += (actual[i] - expected[i]) ** 2;
    level += expected[i] ** 2;
  }
  return Math.sqrt(error / level);
}

const root = fileURLToPath(new URL("..", import.meta.url));
const reference = JSON.parse(execFileSync(process.env.GO ?? "go", ["run", "./cmd/mixerref"], {
  cwd: root, encoding: "utf8", maxBuffer: 64 << 20,
}));
const browser = await chromium.launch({ timeout: 15_000 });
try {
  const page = await browser.newPage();
  // Functions run in the page one by one, so the shared helper is installed as a page global.
  await page.addScriptTag({ content: trackKit.toString() });
  const rendered = await page.evaluate(renderWebAudio, reference);
  assert.equal(rendered.length, reference.mixed.length);
  const error = relativeError(rendered, reference.mixed);
  assert.ok(error < 0.02, `Web Audio differs from the Go mixer by ${(100 * error).toFixed(3)}% RMS`);
  // Swapping the channels must fail, so the check cannot pass on symmetric output.
  const swapped = reference.mixed.map((_, i) => reference.mixed[i ^ 1]);
  assert.ok(relativeError(rendered, swapped) >= 0.02, "the comparison does not distinguish left from right");

  const music = reference.music;
  const played = await page.evaluate(renderMusic, reference);
  assert.equal(played.length, music.mixed.length);
  const musicError = relativeError(played, music.mixed);
  assert.ok(musicError < 0.02, `Web Audio music differs from the Go mixer by ${(100 * musicError).toFixed(3)}% RMS`);
  // The script ends in silence after the stop, and a shifted reference must fail.
  const tail = music.mixed.slice(-2 * 1000);
  assert.ok(tail.every(sample => sample === 0), "the Go music voice did not stop");
  assert.ok(played.slice(-2 * 1000).every(sample => Math.abs(sample) < 1e-6), "the Web Audio music did not stop");
  const late = music.mixed.map((_, i) => music.mixed[i - 2 * 4800] ?? 0);
  assert.ok(relativeError(played, late) >= 0.02, "the music comparison does not detect a late switch");

  const ducked = reference.ducking;
  const duckedAudio = await page.evaluate(renderDucking, reference);
  assert.equal(duckedAudio.length, ducked.mixed.length);
  const duckError = relativeError(duckedAudio, ducked.mixed);
  assert.ok(duckError < 0.02, `Web Audio ducking differs from the Go mixer by ${(100 * duckError).toFixed(3)}% RMS`);
  // Music at full gain throughout must fail, so the check cannot pass on music that never ducks.
  const plain = await page.evaluate(renderDucking, {
    ...reference, ducking: { ...ducked, amount: 1 },
  });
  assert.ok(relativeError(plain, ducked.mixed) >= 0.02, "the ducking comparison does not detect missing ducking");
  const ambient = reference.ambience;
  const ambientAudio = await page.evaluate(renderAmbience, reference);
  assert.equal(ambientAudio.length, ambient.mixed.length);
  const ambientError = relativeError(ambientAudio, ambient.mixed);
  assert.ok(ambientError < 0.02, `Web Audio ambience differs from the Go mixer by ${(100 * ambientError).toFixed(3)}% RMS`);
  assert.ok(ambient.mixed.slice(-2 * 1000).every(sample => Math.abs(sample) > 0), "the music beside the ambience stopped");
  // Only the first request, so that no track ever crossfades, must fail.
  const first = await page.evaluate(renderAmbience, {
    ...reference, ambience: { ...ambient, requests: ambient.requests.slice(0, 1) },
  });
  assert.ok(relativeError(first, ambient.mixed) >= 0.02, "the ambience comparison does not detect missing crossfades");
  console.log(`Mixer parity passed: ${reference.requests.length} overlapping voices within `
    + `${(100 * error).toExponential(1)}% RMS and ${music.requests.length} music requests within `
    + `${(100 * musicError).toExponential(1)}% RMS, ${ducked.requests.length} ducking cues within `
    + `${(100 * duckError).toExponential(1)}% RMS, and ${ambient.requests.length} ambience requests within `
    + `${(100 * ambientError).toExponential(1)}% RMS of the Go mixer in Chromium ${browser.version()}`);
} finally {
  await browser.close();
}
