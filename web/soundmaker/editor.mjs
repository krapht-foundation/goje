/** @file Bind the effect form, waveform view, Web Audio previews, WAV handoff, and the Music panel to the Go Sound Maker documents. */

/**
 * Find a static element in the Sound Maker page.
 * @template {Element} T
 * @param {string} id - Element ID.
 * @returns {T} The corresponding element.
 */
function element(id) {
  return /** @type {T} */ (document.getElementById(id));
}

const SAMPLE_RATE = 48000;
const form = /** @type {HTMLFormElement} */ (element("controls"));
const fields = /** @type {HTMLFieldSetElement} */ (form.querySelector("fieldset"));
const waveform = /** @type {HTMLSelectElement} */ (element("waveform"));
const startHz = /** @type {HTMLInputElement} */ (element("start-hz"));
const endHz = /** @type {HTMLInputElement} */ (element("end-hz"));
const filter = /** @type {HTMLSelectElement} */ (element("filter"));
const cutoffStart = /** @type {HTMLInputElement} */ (element("cutoff-start"));
const cutoffEnd = /** @type {HTMLInputElement} */ (element("cutoff-end"));
const resonance = /** @type {HTMLInputElement} */ (element("resonance"));
const duration = /** @type {HTMLInputElement} */ (element("duration"));
const attack = /** @type {HTMLInputElement} */ (element("attack"));
const release = /** @type {HTMLInputElement} */ (element("release"));
const play = /** @type {HTMLButtonElement} */ (element("play"));
const download = /** @type {HTMLButtonElement} */ (element("download"));
const status = element("status");
const summary = element("summary");
const wave = /** @type {HTMLCanvasElement} */ (element("wave"));
const waveContext = wave.getContext("2d");
const musicForm = /** @type {HTMLFormElement} */ (element("music-form"));
const musicFields = /** @type {HTMLFieldSetElement} */ (musicForm.querySelector("fieldset"));
const score = /** @type {HTMLTextAreaElement} */ (element("score"));
const playMusic = /** @type {HTMLButtonElement} */ (element("play-music"));
const stopMusic = /** @type {HTMLButtonElement} */ (element("stop-music"));
const downloadScore = /** @type {HTMLButtonElement} */ (element("download-score"));
const scoreSummary = element("score-summary");

/**
 * Load Wasm and connect the page to its single effect document.
 * @returns {Promise<void>} Resolves when the effect can be edited, previewed, and downloaded.
 * @throws {Error} When the canvas, Wasm download, or Go core is unavailable.
 */
async function start() {
  if (!waveContext) throw new Error("Canvas is unavailable.");
  const go = new Go();
  const response = await fetch("soundmaker.wasm");
  if (!response.ok) throw new Error(`Wasm download failed: HTTP ${response.status}`);
  const { instance } = await WebAssembly.instantiateStreaming(response, go.importObject);
  go.run(instance).then(() => stop("The Sound Maker core stopped. Reload the page."), error => stop(error.message));
  const core = globalThis.gojeSoundMaker;
  if (!core) throw new Error("The Sound Maker core did not start.");
  const { minHz, maxHz, minDurationMS, maxDurationMS, minCutoffHz, maxCutoffHz, minResonance, maxResonance } = core.limits;
  for (const input of [cutoffStart, cutoffEnd]) [input.min, input.max] = [String(minCutoffHz), String(maxCutoffHz)];
  [resonance.min, resonance.max] = [String(minResonance), String(maxResonance)];
  for (const input of [startHz, endHz]) [input.min, input.max] = [String(minHz), String(maxHz)];
  for (const input of [duration, attack, release]) input.max = String(maxDurationMS);
  duration.min = String(minDurationMS);
  attack.min = release.min = "0";
  /** @type {AudioContext | null} */
  let audio = null;

  /** Disable the fields the draft's waveform and filter do not use; they keep their values. */
  function syncFields() {
    startHz.disabled = endHz.disabled = waveform.value === "noise";
    cutoffStart.disabled = cutoffEnd.disabled = resonance.disabled = filter.value === "";
  }
  waveform.addEventListener("change", syncFields);
  filter.addEventListener("change", syncFields);

  /** Copy the accepted settings into the draft fields, summary, and waveform view. */
  function show() {
    const s = core.settings();
    waveform.value = s.waveform;
    startHz.value = String(s.startHz);
    endHz.value = String(s.endHz);
    duration.value = String(s.durationMS);
    attack.value = String(s.attackMS);
    release.value = String(s.releaseMS);
    filter.value = s.filter;
    cutoffStart.value = String(s.cutoffStartHz);
    cutoffEnd.value = String(s.cutoffEndHz);
    resonance.value = String(s.resonance);
    syncFields();
    const pitch = s.waveform === "noise" ? "" : `, ${s.startHz} to ${s.endHz} Hz`;
    const cutoff = s.filter && `, ${s.filter} ${s.cutoffStartHz} to ${s.cutoffEndHz} Hz, resonance ${s.resonance}`;
    summary.textContent = `${s.waveform}${pitch}, ${s.durationMS} ms, attack ${s.attackMS} ms, release ${s.releaseMS} ms${cutoff}`;
    draw(samples(core.pcm()));
  }

  form.addEventListener("submit", event => {
    event.preventDefault();
    // Empty or fractional drafts reach Go as NaN or fractions so it reports one consistent diagnostic.
    const error = core.apply(waveform.value, startHz.valueAsNumber, endHz.valueAsNumber,
      duration.valueAsNumber, attack.valueAsNumber, release.valueAsNumber,
      filter.value, cutoffStart.valueAsNumber, cutoffEnd.valueAsNumber, resonance.valueAsNumber);
    if (error) {
      message(`Not applied: ${error}`, true);
      return;
    }
    show();
    const { durationMS, filter: applied, resonance: q } = core.settings();
    const clip = applied && q > 30 ? " A resonance above 30 may clip." : "";
    message(`Applied: ${core.pcm().length / 2} samples, ${durationMS} ms.${clip}`);
  });

  play.addEventListener("click", () => {
    try {
      void audio?.close();
      audio = null;
      const context = new AudioContext({ sampleRate: SAMPLE_RATE });
      audio = context;
      const data = samples(core.pcm());
      const buffer = context.createBuffer(1, data.length, SAMPLE_RATE);
      buffer.copyToChannel(data, 0);
      const source = context.createBufferSource();
      source.buffer = buffer;
      source.connect(context.destination);
      source.addEventListener("ended", () => {
        // A newer preview already closed this context and owns the status line.
        if (audio !== context) return;
        audio = null;
        void context.close();
        message("Preview finished.");
      });
      source.start();
      message("Playing preview.");
    } catch (error) {
      message(`Preview unavailable: ${error instanceof Error ? error.message : String(error)}`, true);
    }
  });

  download.addEventListener("click", () => {
    const bytes = core.exportWAV();
    if (typeof bytes === "string") {
      message(bytes, true);
      return;
    }
    const url = URL.createObjectURL(new Blob([bytes], { type: "audio/wav" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = "sound.wav";
    link.click();
    // Let the browser consume the URL before releasing the blob.
    setTimeout(() => URL.revokeObjectURL(url), 0);
    message(`Downloaded sound.wav, ${bytes.length} bytes.`);
  });

  /** @type {AudioContext | null} */
  let loop = null;

  /** Copy the accepted score into the editor and its summary. */
  function showScore() {
    const text = core.score();
    score.value = text;
    const { tempo, steps, channels } = JSON.parse(text);
    const notes = channels.reduce((sum, channel) => sum + channel.notes.length, 0);
    const seconds = (core.scorePCM().length / 2 / SAMPLE_RATE).toFixed(2);
    scoreSummary.textContent = `${tempo} BPM, ${steps} steps, ${channels.length} channels, ${notes} notes, ${seconds} s loop`;
  }

  /** Stop the looping preview, if any. */
  function endLoop() {
    void loop?.close();
    loop = null;
  }

  musicForm.addEventListener("submit", event => {
    event.preventDefault();
    const error = core.applyScore(score.value);
    if (error) {
      message(`Score not applied: ${error}`, true);
      return;
    }
    endLoop();
    showScore();
    message(`Score applied: ${core.scorePCM().length / 2} samples per loop.`);
  });

  playMusic.addEventListener("click", () => {
    try {
      endLoop();
      const context = new AudioContext({ sampleRate: SAMPLE_RATE });
      loop = context;
      const data = samples(core.scorePCM());
      const buffer = context.createBuffer(1, data.length, SAMPLE_RATE);
      buffer.copyToChannel(data, 0);
      const source = context.createBufferSource();
      source.buffer = buffer;
      source.loop = true;
      source.connect(context.destination);
      source.start();
      message("Playing score loop.");
    } catch (error) {
      message(`Preview unavailable: ${error instanceof Error ? error.message : String(error)}`, true);
    }
  });

  stopMusic.addEventListener("click", () => {
    endLoop();
    message("Score loop stopped.");
  });

  downloadScore.addEventListener("click", () => {
    const text = core.score();
    const url = URL.createObjectURL(new Blob([text], { type: "application/json" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = "score.json";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 0);
    message(`Downloaded score.json, ${new TextEncoder().encode(text).length} bytes.`);
  });

  show();
  showScore();
  fields.disabled = play.disabled = download.disabled = false;
  musicFields.disabled = playMusic.disabled = stopMusic.disabled = downloadScore.disabled = false;
  message("Ready.");
}

/**
 * Convert packed little-endian signed 16-bit PCM into Web Audio floats.
 * @param {Uint8Array} pcm - Bytes from the Go core, two per sample.
 * @returns {Float32Array} Samples in [-1, 1), each int16 / 32768.
 */
function samples(pcm) {
  const view = new DataView(pcm.buffer, pcm.byteOffset, pcm.byteLength);
  const out = new Float32Array(pcm.byteLength >> 1);
  for (let i = 0; i < out.length; i++) out[i] = view.getInt16(i * 2, true) / 32768;
  return out;
}

/**
 * Draw the sound as a min/max envelope per pixel column around a zero baseline.
 * @param {Float32Array} data - Samples in [-1, 1).
 */
function draw(data) {
  const ctx = /** @type {CanvasRenderingContext2D} */ (waveContext);
  const { width, height } = wave;
  const mid = height / 2;
  ctx.clearRect(0, 0, width, height);
  ctx.fillStyle = getComputedStyle(wave).color;
  ctx.globalAlpha = 0.4;
  ctx.fillRect(0, Math.floor(mid), width, 1);
  ctx.globalAlpha = 1;
  for (let x = 0; x < width; x++) {
    const from = Math.floor((x * data.length) / width);
    const to = Math.max(from + 1, Math.floor(((x + 1) * data.length) / width));
    if (from >= data.length) break;
    let low = 0;
    let high = 0;
    for (let i = from; i < Math.min(to, data.length); i++) {
      low = Math.min(low, data[i]);
      high = Math.max(high, data[i]);
    }
    const top = Math.floor(mid - high * mid);
    ctx.fillRect(x, top, 1, Math.max(1, Math.ceil(mid - low * mid) - top));
  }
}

/**
 * Show a message without treating diagnostics as markup.
 * @param {string} text - Visible diagnostic or status.
 * @param {boolean} [error] - Whether the message reports a failure.
 */
function message(text, error = false) {
  status.textContent = text;
  status.toggleAttribute("data-error", error);
}

/** @param {string} text - Diagnostic describing why editing stopped. */
function stop(text) {
  fields.disabled = play.disabled = download.disabled = true;
  musicFields.disabled = playMusic.disabled = stopMusic.disabled = downloadScore.disabled = true;
  message(text, true);
}

start().catch(error => stop(error.message));
