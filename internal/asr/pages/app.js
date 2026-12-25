/* vivat local ASR page: SenseVoice-Small int8 + Silero VAD on onnxruntime-web WASM.
   Pipeline: decode audio -> Silero VAD chunks (<=15s) -> Kaldi fbank 80 (25/10ms) +
   LFR(7,6) + CMVN -> SenseVoice CTC greedy -> tokens/timestamps/segments.
   POSTs JSON to /result. No network outside 127.0.0.1. */
(async () => {
  const postError = (e) => fetch('/error', { method: 'POST', body: String((e && e.stack) || e) });
  try {
    const q = new URLSearchParams(location.search);
    const langKey = (q.get('lang') || 'auto').toLowerCase();
    const itn = q.get('itn') !== '0';
    if (!window.ort) throw new Error('onnxruntime-web failed to load');
    ort.env.wasm.wasmPaths = new URL('/ort/', location.href).href;
    ort.env.wasm.numThreads = Math.max(1, Math.min(8, navigator.hardwareConcurrency || 4));
    ort.env.wasm.proxy = false;
    ort.env.logLevel = 'error';

    const t0 = performance.now();
    const [meta, tokensTxt, modelBuf, vadBuf, audioBuf] = await Promise.all([
      fetch('/meta').then((r) => r.json()),
      fetch('/tokens').then((r) => r.text()),
      fetch('/model').then((r) => { if (!r.ok) throw new Error('model fetch HTTP ' + r.status); return r.arrayBuffer(); }),
      fetch('/vad').then((r) => { if (!r.ok) throw new Error('vad fetch HTTP ' + r.status); return r.arrayBuffer(); }),
      fetch('/audio').then((r) => { if (!r.ok) throw new Error('audio fetch HTTP ' + r.status); return r.arrayBuffer(); }),
    ]);
    const tFetched = performance.now();

    const session = await ort.InferenceSession.create(new Uint8Array(modelBuf), { executionProviders: ['wasm'], graphOptimizationLevel: 'all' });
    const vadSession = await ort.InferenceSession.create(new Uint8Array(vadBuf), { executionProviders: ['wasm'], graphOptimizationLevel: 'all' });
    const tLoaded = performance.now();

    // ---- audio decode -> 16 kHz mono ----
    const actx = new OfflineAudioContext(1, 1, 16000);
    const abuf = await actx.decodeAudioData(audioBuf);
    const samples = new Float32Array(abuf.length);
    for (let c = 0; c < abuf.numberOfChannels; c++) {
      const ch = abuf.getChannelData(c);
      const inv = 1 / abuf.numberOfChannels;
      for (let i = 0; i < ch.length; i++) samples[i] += ch[i] * inv;
    }
    const duration = samples.length / 16000;

    // ---- tokens table ----
    const sym = new Map();
    for (const ln of tokensTxt.split(/\r?\n/)) {
      if (!ln) continue;
      const sp = ln.lastIndexOf(' ');
      if (sp < 0) continue;
      sym.set(Number(ln.slice(sp + 1)), ln.slice(0, sp));
    }

    // ---- Silero VAD ----
    const SR = 16000, WIN = 512, THR = 0.5;
    const MIN_SPEECH = Math.round(0.25 * SR), MIN_SIL_WIN = Math.round(0.5 * SR / WIN), MAX_SPEECH = Math.round(15 * SR);
    const tVad0 = performance.now();
    const rawSegs = [];
    {
      let h = new Float32Array(128), c = new Float32Array(128);
      let speechStart = -1, lastSpeechEnd = -1, silenceWin = 0;
      const nWin = Math.floor(samples.length / WIN);
      const hT = () => new ort.Tensor('float32', h, [2, 1, 64]);
      const cT = () => new ort.Tensor('float32', c, [2, 1, 64]);
      for (let w = 0; w < nWin; w++) {
        const off = w * WIN;
        const out = await vadSession.run({
          x: new ort.Tensor('float32', samples.subarray(off, off + WIN), [1, WIN]),
          h: hT(), c: cT(),
        });
        h = out.new_h.data; c = out.new_c.data;
        const p = out.prob.data[0];
        if (p >= THR) {
          if (speechStart < 0) speechStart = off;
          lastSpeechEnd = off + WIN;
          silenceWin = 0;
          if (lastSpeechEnd - speechStart >= MAX_SPEECH) {
            rawSegs.push({ start: speechStart, end: lastSpeechEnd });
            speechStart = -1;
            silenceWin = 0;
          }
        } else if (speechStart >= 0) {
          silenceWin++;
          if (silenceWin >= MIN_SIL_WIN) {
            if (lastSpeechEnd - speechStart >= MIN_SPEECH) rawSegs.push({ start: speechStart, end: lastSpeechEnd });
            speechStart = -1;
            silenceWin = 0;
          }
        }
      }
      if (speechStart >= 0 && lastSpeechEnd - speechStart >= MIN_SPEECH) rawSegs.push({ start: speechStart, end: lastSpeechEnd });
    }
    // merge nearby speech first (gap <= 1.2s, merged <= 15s), then pad each
    // merged span and split anything still over 15s at a quiet boundary.
    // Chunks never overlap (overlapping the same audio twice duplicates text).
    const PRE = Math.round(0.25 * SR), POST = Math.round(0.45 * SR), GAP = Math.round(1.2 * SR), CAP = 15 * SR;
    const merged = [];
    for (const s of rawSegs) {
      const last = merged[merged.length - 1];
      if (last && s.start - last.end <= GAP && s.end - last.start <= CAP) {
        if (s.end > last.end) last.end = s.end;
      } else {
        merged.push({ start: s.start, end: s.end });
      }
    }
    // quietCut picks the lowest-energy 20 ms window in [lo, hi] (min >= minCut).
    const quietCut = (lo, hi, minCut) => {
      lo = Math.max(minCut, lo);
      if (hi <= lo) return Math.max(minCut, hi);
      const W = Math.round(0.02 * SR), STEP = Math.round(0.01 * SR);
      let best = hi, bestE = Infinity;
      for (let p = lo; p + W <= hi; p += STEP) {
        let e = 0;
        for (let i = 0; i < W; i++) { const v = samples[p + i]; e += v * v; }
        if (e < bestE) { bestE = e; best = p; }
      }
      return best;
    };
    const chunks = [];
    let prevEnd = 0;
    for (const s of merged) {
      const st = Math.max(prevEnd, Math.max(0, s.start - PRE));
      let en = Math.min(samples.length, s.end + POST);
      if (en <= st) continue;
      let cur = st;
      while (en - cur > CAP) {
        // look back up to 2s for a quiet cut point, but never cut before +5s
        const cut = quietCut(cur + CAP - 2 * SR, cur + CAP, cur + 5 * SR);
        chunks.push({ start: cur, end: cut });
        cur = cut;
      }
      chunks.push({ start: cur, end: en });
      prevEnd = en;
    }
    const vadMs = Math.round(performance.now() - tVad0);

    // ---- feature extraction (Kaldi fbank 80 + LFR(7,6) + CMVN) ----
    const FL = 400, FS = 160, PAD = 512, DIM = 80;
    const WIN_W = new Float32Array(FL);
    for (let i = 0; i < FL; i++) WIN_W[i] = 0.54 - 0.46 * Math.cos(2 * Math.PI * i / (FL - 1));
    const BANKS = (() => {
      const Mel = (f) => 1127 * Math.log(1 + f / 700);
      const melLow = Mel(20), melHigh = Mel(8000), delta = (melHigh - melLow) / (DIM + 1);
      const fftWidth = SR / PAD, nb = PAD / 2;
      const banks = [];
      for (let b = 0; b < DIM; b++) {
        const left = melLow + b * delta, center = left + delta, right = center + delta;
        const w = new Float32Array(nb);
        for (let k = 0; k < nb; k++) {
          const mel = Mel(k * fftWidth);
          if (mel > left && mel < right) w[k] = mel <= center ? (mel - left) / (center - left) : (right - mel) / (right - center);
        }
        banks.push(w);
      }
      return banks;
    })();
    function fft(re, im) {
      const n = re.length;
      for (let i = 1, j = 0; i < n; i++) {
        let bit = n >> 1;
        for (; j & bit; bit >>= 1) j ^= bit;
        j ^= bit;
        if (i < j) { let t = re[i]; re[i] = re[j]; re[j] = t; t = im[i]; im[i] = im[j]; im[j] = t; }
      }
      for (let len = 2; len <= n; len <<= 1) {
        const ang = -2 * Math.PI / len, wr = Math.cos(ang), wi = Math.sin(ang), half = len >> 1;
        for (let i = 0; i < n; i += len) {
          let cr = 1, ci = 0;
          for (let j = 0; j < half; j++) {
            const a = i + j, b2 = a + half;
            const ur = re[a], ui = im[a];
            const xr = re[b2], xi = im[b2];
            const vr = xr * cr - xi * ci, vi = xr * ci + xi * cr;
            re[a] = ur + vr; im[a] = ui + vi; re[b2] = ur - vr; im[b2] = ui - vi;
            const ncr = cr * wr - ci * wi; ci = cr * wi + ci * wr; cr = ncr;
          }
        }
      }
    }
    const fbank = (x, n) => {
      const nFrames = n >= FL ? 1 + Math.floor((n - FL) / FS) : 0;
      const out = new Float32Array(nFrames * DIM);
      const re = new Float64Array(PAD), im = new Float64Array(PAD), fr = new Float32Array(FL);
      const eps = 1.1920929e-7;
      for (let f = 0; f < nFrames; f++) {
        const off = f * FS;
        let mean = 0;
        for (let i = 0; i < FL; i++) { fr[i] = x[off + i] * 32768; mean += fr[i]; }
        mean /= FL;
        for (let i = 0; i < FL; i++) fr[i] -= mean;
        for (let i = FL - 1; i > 0; i--) fr[i] -= 0.97 * fr[i - 1];
        fr[0] -= 0.97 * fr[0];
        for (let i = 0; i < FL; i++) fr[i] *= WIN_W[i];
        for (let i = 0; i < PAD; i++) { re[i] = i < FL ? fr[i] : 0; im[i] = 0; }
        fft(re, im);
        const P = new Float64Array(PAD / 2);
        for (let k = 0; k < PAD / 2; k++) P[k] = re[k] * re[k] + im[k] * im[k];
        for (let b = 0; b < DIM; b++) {
          const w = BANKS[b];
          let e = 0;
          for (let k = 0; k < PAD / 2; k++) e += P[k] * w[k];
          out[f * DIM + b] = Math.log(Math.max(e, eps));
        }
      }
      return { frames: out, nFrames };
    };
    const LFR_M = meta.lfr_window_size, LFR_N = meta.lfr_window_shift, FDIM = DIM * LFR_M;
    const lfr = (frames, nFrames) => {
      const outN = 1 + Math.floor((nFrames - 1) / LFR_N);
      const out = new Float32Array(outN * FDIM);
      const left = Math.floor((LFR_M - 1) / 2);
      for (let i = 0; i < outN; i++) {
        const center = i * LFR_N;
        const leftPad = center < left ? left - center : 0;
        const first = center < left ? 0 : center - left;
        const maxOff = nFrames - 1 - first;
        for (let j = 0; j < LFR_M; j++) {
          let src = 0;
          if (j >= leftPad) {
            const o = j - leftPad;
            src = o > maxOff ? nFrames - 1 : first + o;
          }
          out.set(frames.subarray(src * DIM, src * DIM + DIM), i * FDIM + j * DIM);
        }
      }
      return { feat: out, outN };
    };
    const cmvn = (feat) => {
      const neg = meta.neg_mean, inv = meta.inv_stddev, d = neg.length;
      const out = new Float32Array(feat.length);
      for (let i = 0; i < feat.length; i++) out[i] = (feat[i] + neg[i % d]) * inv[i % d];
      return out;
    };

    // ---- CTC greedy decode ----
    const langId = (meta.lang2id && meta.lang2id[langKey] !== undefined) ? meta.lang2id[langKey] : (meta.lang2id ? meta.lang2id.auto : 0);
    const textNorm = itn ? meta.with_itn : meta.without_itn;
    const TAG = /^<\|.*\|>$/;
    const stripTag = (s) => String(s || '').replace(/^<\|/, '').replace(/\|>$/, '');
    const tokens = [];
    const langVotes = new Map(), emoVotes = new Map(), evVotes = new Map();
    const vote = (m, v) => { if (!v) return; m.set(v, (m.get(v) || 0) + 1); };
    const tInf0 = performance.now();
    for (const ch of chunks) {
      const seg = samples.subarray(ch.start, ch.end);
      const { frames, nFrames } = fbank(seg, seg.length);
      if (nFrames < 2) continue;
      const { feat, outN } = lfr(frames, nFrames);
      if (outN < 1) continue;
      const x = cmvn(feat);
      const feeds = {
        x: new ort.Tensor('float32', x, [1, outN, FDIM]),
        x_length: new ort.Tensor('int32', Int32Array.from([outN]), [1]),
        language: new ort.Tensor('int32', Int32Array.from([langId]), [1]),
        text_norm: new ort.Tensor('int32', Int32Array.from([textNorm]), [1]),
      };
      const out = await session.run(feeds);
      const lg = out.logits;
      const T = lg.dims[1], V = lg.dims[2], data = lg.data;
      let prev = -1;
      const toks = [], framesOut = [];
      for (let t = 0; t < T; t++) {
        const base = t * V;
        let best = 0, bv = data[base];
        for (let v = 1; v < V; v++) { const val = data[base + v]; if (val > bv) { bv = val; best = v; } }
        if (best !== prev) {
          if (best !== 0) { toks.push(best); framesOut.push(t); }
          prev = best;
        }
      }
      if (toks.length >= 3) {
        vote(langVotes, stripTag(sym.get(toks[0])));
        vote(emoVotes, stripTag(sym.get(toks[1])));
        vote(evVotes, stripTag(sym.get(toks[2])));
      }
      const chunkStart = ch.start / SR;
      for (let i = 4; i < toks.length; i++) {
        const piece = sym.get(toks[i]);
        if (piece === undefined) continue;
        const text = piece.replace(/\u2581/g, ' ');
        if (TAG.test(piece)) continue;
        tokens.push({ text, t: chunkStart + 0.06 * Math.max(0, framesOut[i] - 4), chunkEnd: ch.end / SR });
      }
    }
    const inferMs = Math.round(performance.now() - tInf0);
    const pick = (m) => { let best = '', n = -1; for (const [k, c] of m) { if (c > n) { best = k; n = c; } } return best; };

    // ---- assemble text + sentence segments ----
    let full = '';
    for (const tk of tokens) full += tk.text;
    full = full.replace(/[ \t]+/g, ' ').trim();
    const segments = [];
    let cur = { text: '', start: 0, end: 0, started: false };
    const flush = (end) => {
      const text = cur.text.replace(/[ \t]+/g, ' ').trim();
      if (text) segments.push({ start: Math.round(cur.start * 1000) / 1000, end: Math.round(Math.max(end, cur.start + 0.06) * 1000) / 1000, text });
      cur = { text: '', start: 0, end: 0, started: false };
    };
    // display width: CJK/fullwidth = 1, other chars = 0.5 (42 CJK chars ~ 84 latin)
    const dispWidth = (str) => { let w = 0; for (const chchar of str) w += /[\u2e80-\u9fff\uf900-\ufaff\uff00-\uffef]/.test(chchar) ? 1 : 0.5; return w; };
    for (const tk of tokens) {
      if (!cur.started) { cur.start = tk.t; cur.started = true; }
      cur.text += tk.text;
      cur.end = tk.t + 0.06;
      const trimmed = cur.text.trim();
      const dur = cur.end - cur.start;
      const endsSentence = /[。！？!?;；]\s*$/.test(trimmed);
      if (endsSentence || dur >= 8 || dispWidth(trimmed) >= 42) flush(cur.end);
    }
    if (cur.started) flush(cur.end);

    const payload = {
      ok: true,
      text: full,
      language: pick(langVotes),
      emotion: pick(emoVotes),
      event: pick(evVotes),
      duration,
      chunks: chunks.map((c) => ({ start: c.start / SR, end: c.end / SR })),
      segments,
      timings: {
        fetchMs: Math.round(tFetched - t0),
        loadMs: Math.round(tLoaded - tFetched),
        vadMs,
        inferMs,
        totalMs: Math.round(performance.now() - t0),
      },
    };
    await fetch('/result', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
  } catch (e) {
    await postError(e);
  }
})();
