/* vivat local OCR page: PP-OCRv6 (det + rec ONNX) on onnxruntime-web WebGPU
   (WASM fallback) inside the render host browser. No OpenCV: detection uses
   connected components on the DBNet probability map, recognition uses
   axis-aligned crops + CTC greedy decode with the model's character dict.
   Fetches /meta, /job then each frame, POSTs /result. */
(async () => {
  const post = (path, body) =>
    fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  const fail = async (e) => {
    try {
      await post('/error', { error: String((e && (e.stack || e.message)) || e) });
    } catch {
      /* ignore */
    }
  };
  try {
    if (!window.ort) throw new Error('onnxruntime-web failed to load');
    ort.env.wasm.wasmPaths = new URL('/ort/', location.href).href;
    ort.env.wasm.numThreads = Math.max(1, Math.min(8, navigator.hardwareConcurrency || 4));
    ort.env.wasm.proxy = false;
    ort.env.logLevel = 'error';

    const t0 = performance.now();
    const [meta, job] = await Promise.all([fetch('/meta').then((r) => r.json()), fetch('/job').then((r) => r.json())]);
    const [detBuf, recBuf] = await Promise.all([
      fetch('/model/det.onnx').then((r) => { if (!r.ok) throw new Error('det model HTTP ' + r.status); return r.arrayBuffer(); }),
      fetch('/model/rec.onnx').then((r) => { if (!r.ok) throw new Error('rec model HTTP ' + r.status); return r.arrayBuffer(); }),
    ]);
    const tFetch = performance.now();

    // Prefer WebGPU; if either session cannot be created there, fall back to WASM for both.
    let detSession = null;
    let recSession = null;
    let detProvider = '';
    let recProvider = '';
    if (navigator.gpu) {
      try {
        detSession = await ort.InferenceSession.create(new Uint8Array(detBuf), { executionProviders: ['webgpu'], graphOptimizationLevel: 'all' });
        detProvider = 'webgpu';
        recSession = await ort.InferenceSession.create(new Uint8Array(recBuf), { executionProviders: ['webgpu'], graphOptimizationLevel: 'all' });
        recProvider = 'webgpu';
      } catch (e) {
        console.warn('OCR WebGPU session failed, falling back to WASM:', e);
        if (detSession && typeof detSession.release === 'function') {
          try { await detSession.release(); } catch { /* ignore */ }
        }
        detSession = null;
        recSession = null;
        detProvider = '';
        recProvider = '';
      }
    }
    if (!detSession) {
      detSession = await ort.InferenceSession.create(new Uint8Array(detBuf), { executionProviders: ['wasm'], graphOptimizationLevel: 'all' });
      detProvider = 'wasm';
    }
    if (!recSession) {
      recSession = await ort.InferenceSession.create(new Uint8Array(recBuf), { executionProviders: ['wasm'], graphOptimizationLevel: 'all' });
      recProvider = 'wasm';
    }
    const tLoaded = performance.now();

    const detCfg = meta.det || {};
    const recCfg = meta.rec || {};
    const charDict = recCfg.charDict || [];
    const recShape = recCfg.imageShape || [3, 48, 320];

    function newCanvas(w, h) {
      const c = document.createElement('canvas');
      c.width = Math.max(1, w | 0);
      c.height = Math.max(1, h | 0);
      return c;
    }

    function detPreprocess(srcCanvas, cw, ch) {
      const limitSideLen = Math.max(32, detCfg.limitSideLen || 960);
      const limitType = detCfg.limitType || 'max';
      const maxSideLimit = Math.max(32, detCfg.maxSideLimit || 4000);
      let scale = 1;
      if (limitType === 'max') {
        const maxSide = Math.max(cw, ch);
        if (maxSide > limitSideLen) scale = limitSideLen / maxSide;
      } else {
        const minSide = Math.min(cw, ch);
        if (minSide < limitSideLen) scale = limitSideLen / Math.max(1, minSide);
      }
      let dstW = Math.max(32, Math.round((cw * scale) / 32) * 32);
      let dstH = Math.max(32, Math.round((ch * scale) / 32) * 32);
      if (Math.max(dstW, dstH) > maxSideLimit) {
        const ls = maxSideLimit / Math.max(dstW, dstH);
        dstW = Math.max(32, Math.floor(dstW * ls));
        dstH = Math.max(32, Math.floor(dstH * ls));
      }
      dstW = Math.min(maxSideLimit, Math.max(32, Math.round(dstW / 32) * 32));
      dstH = Math.min(maxSideLimit, Math.max(32, Math.round(dstH / 32) * 32));
      const c = newCanvas(dstW, dstH);
      const ctx = c.getContext('2d', { willReadFrequently: true });
      ctx.drawImage(srcCanvas, 0, 0, cw, ch, 0, 0, dstW, dstH);
      const rgba = ctx.getImageData(0, 0, dstW, dstH).data;
      const hw = dstW * dstH;
      const data = new Float32Array(3 * hw);
      const mean = detCfg.mean || [0.485, 0.456, 0.406];
      const std = detCfg.std || [0.229, 0.224, 0.225];
      const sc = detCfg.scale || 1 / 255;
      for (let i = 0, p = 0; i < hw; i++, p += 4) {
        const b = rgba[p + 2] * sc;
        const g = rgba[p + 1] * sc;
        const r = rgba[p] * sc;
        data[i] = (b - mean[0]) / std[0];
        data[i + hw] = (g - mean[1]) / std[1];
        data[i + 2 * hw] = (r - mean[2]) / std[2];
      }
      return { data, dstW, dstH };
    }

    function decodeDet(pred, ow, oh, cw, ch) {
      const thresh = detCfg.thresh ?? 0.3;
      const boxThresh = detCfg.boxThresh ?? 0.6;
      const unclipRatio = detCfg.unclipRatio ?? 2;
      const visited = new Uint8Array(ow * oh);
      const stack = new Int32Array(ow * oh);
      const boxes = [];
      for (let y0 = 0; y0 < oh; y0++) {
        for (let x0 = 0; x0 < ow; x0++) {
          const start = y0 * ow + x0;
          if (visited[start] || pred[start] <= thresh) continue;
          let sp = 0;
          stack[sp++] = start;
          visited[start] = 1;
          let minX = x0, maxX = x0, minY = y0, maxY = y0, count = 0, sum = 0;
          while (sp > 0) {
            const idx = stack[--sp];
            const y = (idx / ow) | 0;
            const x = idx - y * ow;
            count++;
            sum += pred[idx];
            if (x < minX) minX = x;
            if (x > maxX) maxX = x;
            if (y < minY) minY = y;
            if (y > maxY) maxY = y;
            for (let dy = -1; dy <= 1; dy++) {
              const ny = y + dy;
              if (ny < 0 || ny >= oh) continue;
              for (let dx = -1; dx <= 1; dx++) {
                if (dx === 0 && dy === 0) continue;
                const nx = x + dx;
                if (nx < 0 || nx >= ow) continue;
                const ni = ny * ow + nx;
                if (!visited[ni] && pred[ni] > thresh) {
                  visited[ni] = 1;
                  stack[sp++] = ni;
                }
              }
            }
          }
          if (count < 4) continue;
          const bw = maxX - minX + 1;
          const bh = maxY - minY + 1;
          if (Math.min(bw, bh) < 3) continue;
          const score = sum / count;
          if (score < boxThresh) continue;
          const d = (bw * bh * unclipRatio) / (2 * (bw + bh));
          let xa = minX - d;
          let ya = minY - d;
          let xb = maxX + 1 + d;
          let yb = maxY + 1 + d;
          const sx = cw / ow;
          const sy = ch / oh;
          xa = Math.max(0, Math.min(cw, Math.round(xa * sx)));
          ya = Math.max(0, Math.min(ch, Math.round(ya * sy)));
          xb = Math.max(0, Math.min(cw, Math.round(xb * sx)));
          yb = Math.max(0, Math.min(ch, Math.round(yb * sy)));
          if (xb - xa < 5 || yb - ya < 3) continue;
          boxes.push({ box: [xa, ya, xb, yb], score });
        }
      }
      boxes.sort((a, b) => a.box[1] - b.box[1] || a.box[0] - b.box[0]);
      return boxes;
    }

    function recTensor(srcCanvas, box) {
      const [x0, y0, x1, y1] = box;
      const cw = Math.max(1, x1 - x0);
      const ch = Math.max(1, y1 - y0);
      const targetH = recShape[1] || 48;
      const baseW = recShape[2] || 320;
      const ratio = cw / Math.max(1, ch);
      const maxWh = Math.max(baseW / Math.max(1, targetH), ratio);
      const recW = Math.max(1, Math.min(3200, Math.trunc(targetH * maxWh)));
      const resizedW = Math.min(recW, Math.ceil(targetH * ratio));
      const c = newCanvas(resizedW, targetH);
      const ctx = c.getContext('2d', { willReadFrequently: true });
      ctx.drawImage(srcCanvas, x0, y0, cw, ch, 0, 0, resizedW, targetH);
      const rgba = ctx.getImageData(0, 0, resizedW, targetH).data;
      const chw = new Float32Array(3 * targetH * recW);
      const dstPlane = targetH * recW;
      const srcPlane = targetH * resizedW;
      for (let y = 0; y < targetH; y++) {
        for (let x = 0; x < resizedW; x++) {
          const p = (y * resizedW + x) * 4;
          const b = (rgba[p + 2] / 255 - 0.5) / 0.5;
          const g = (rgba[p + 1] / 255 - 0.5) / 0.5;
          const r = (rgba[p] / 255 - 0.5) / 0.5;
          const q = y * resizedW + x;
          chw[q] = b;
          chw[srcPlane + q] = g;
          chw[2 * srcPlane + q] = r;
        }
      }
      // Move the resized image (which occupies width resizedW) into a padded width recW plane.
      if (recW !== resizedW) {
        const padded = new Float32Array(3 * dstPlane);
        for (let chn = 0; chn < 3; chn++) {
          for (let y = 0; y < targetH; y++) {
            const src = chn * srcPlane + y * resizedW;
            const dst = chn * dstPlane + y * recW;
            padded.set(chw.subarray(src, src + resizedW), dst);
          }
        }
        return { data: padded, width: recW };
      }
      return { data: chw, width: recW };
    }

    function decodeCTC(tensor) {
      const dims = tensor.dims;
      const T = dims[1];
      const classes = dims[2];
      const data = tensor.data;
      let prev = -1;
      let text = '';
      let total = 0;
      let n = 0;
      for (let t = 0; t < T; t++) {
        const base = t * classes;
        let best = 0;
        let bv = -Infinity;
        for (let c = 0; c < classes; c++) {
          const v = data[base + c];
          if (v > bv) { bv = v; best = c; }
        }
        if (best > 0 && best !== prev) {
          const di = best - 1;
          if (di >= 0 && di < charDict.length) {
            text += charDict[di];
            total += bv;
            n++;
          }
        }
        prev = best;
      }
      return { text, score: n ? total / n : 0 };
    }

    const frames = [];
    const timings = { loadMs: 0, inferMs: 0, totalMs: 0, frameCount: 0 };
    for (const frame of job.frames || []) {
      const started = performance.now();
      const resp = await fetch(frame.url);
      if (!resp.ok) throw new Error('frame fetch HTTP ' + resp.status);
      // Normalize JPEG EXIF orientation before cropping/recognition (images and frames alike).
      const bmp = await createImageBitmap(await resp.blob(), { imageOrientation: 'from-image' });
      const bw = bmp.width;
      const bh = bmp.height;
      const band = job.band || null;
      let sy = 0;
      let ch = bh;
      if (band) {
        sy = Math.max(0, Math.min(bh - 1, Math.round(bh * band[0])));
        const ey = Math.max(sy + 1, Math.min(bh, Math.round(bh * band[1])));
        ch = ey - sy;
      }
      const src = newCanvas(bw, ch);
      const sctx = src.getContext('2d', { willReadFrequently: true });
      sctx.drawImage(bmp, 0, sy, bw, ch, 0, 0, bw, ch);
      if (typeof bmp.close === 'function') bmp.close();

      const prep = detPreprocess(src, bw, ch);
      const detIn = new ort.Tensor('float32', prep.data, [1, 3, prep.dstH, prep.dstW]);
      const detOutMap = await detSession.run({ x: detIn });
      const detOut = detOutMap[Object.keys(detOutMap)[0]];
      const oh = detOut.dims[2];
      const ow = detOut.dims[3];
      const boxes = decodeDet(detOut.data, ow, oh, bw, ch);
      const items = [];
      for (const b of boxes) {
        const rt = recTensor(src, b.box);
        const recIn = new ort.Tensor('float32', rt.data, [1, 3, recShape[1] || 48, rt.width]);
        const recOutMap = await recSession.run({ x: recIn });
        const recOut = recOutMap[Object.keys(recOutMap)[0]];
        const dec = decodeCTC(recOut);
        if (dec.text.trim()) {
          items.push({
            text: dec.text,
            score: dec.score,
            box: [b.box[0], b.box[1] + sy, b.box[2], b.box[3] + sy],
            detScore: b.score,
          });
        }
      }
      items.sort((a, b) => a.box[1] - b.box[1] || a.box[0] - b.box[0]);
      const ms = Math.round(performance.now() - started);
      frames.push({ t: frame.t, width: bw, height: bh, items, ms });
      timings.inferMs += ms;
    }
    timings.loadMs = Math.round(tLoaded - tFetch);
    timings.totalMs = Math.round(performance.now() - t0);
    timings.frameCount = frames.length;
    timings.backend = { det: detProvider, rec: recProvider };
    await post('/result', { ok: true, frames, timings });
  } catch (e) {
    await fail(e);
  }
})();
