/* vivat local cutout page: run BiRefNet-lite-512 (512) with
   onnxruntime-web WASM in the render host browser and POST the RGBA PNG back
   to /result. The page never touches the network outside 127.0.0.1. */
(async () => {
  const postError = (e) => fetch('/error', { method: 'POST', body: String((e && e.stack) || e) });
  try {
    const q = new URLSearchParams(location.search);
    const kind = q.get('kind') || 'birefnet';
    if (!window.ort) throw new Error('onnxruntime-web failed to load');
    ort.env.wasm.wasmPaths = new URL('/ort/', location.href).href;
    ort.env.wasm.numThreads = Math.max(1, Math.min(8, navigator.hardwareConcurrency || 4));
    ort.env.wasm.proxy = false;
    ort.env.logLevel = 'error';

    const cfg = { size: 512, post: 'sigmoid' };

    const t0 = performance.now();
    const modelResp = await fetch('/model');
    if (!modelResp.ok) throw new Error('model fetch HTTP ' + modelResp.status);
    const modelBuf = await modelResp.arrayBuffer();
    const t1 = performance.now();
    const session = await ort.InferenceSession.create(new Uint8Array(modelBuf), {
      executionProviders: ['wasm'],
      graphOptimizationLevel: 'all',
    });
    const t2 = performance.now();

    const img = new Image();
    img.src = '/input';
    await img.decode();
    const sw = img.naturalWidth, sh = img.naturalHeight;
    if (!sw || !sh) throw new Error('input image could not be decoded');

    const size = cfg.size;
    const pre = document.createElement('canvas');
    pre.width = size; pre.height = size;
    const pctx = pre.getContext('2d', { willReadFrequently: true });
    pctx.imageSmoothingEnabled = true; pctx.imageSmoothingQuality = 'high';
    pctx.drawImage(img, 0, 0, size, size);
    const px = pctx.getImageData(0, 0, size, size).data;
    const plane = size * size;
    const data = new Float32Array(3 * plane);
    for (let i = 0; i < plane; i++) {
      data[i] = (px[i * 4] / 255 - 0.485) / 0.229;
      data[plane + i] = (px[i * 4 + 1] / 255 - 0.456) / 0.224;
      data[2 * plane + i] = (px[i * 4 + 2] / 255 - 0.406) / 0.225;
    }
    const t3 = performance.now();
    const feeds = {};
    feeds[session.inputNames[0]] = new ort.Tensor('float32', data, [1, 3, size, size]);
    const out = await session.run(feeds);
    const raw = out[session.outputNames[0]].data;
    const t4 = performance.now();

    let mn = Infinity, mx = -Infinity;
    for (let i = 0; i < plane; i++) {
      const v = raw[i];
      if (v < mn) mn = v;
      if (v > mx) mx = v;
    }
    const range = mx - mn || 1;
    const mask = document.createElement('canvas');
    mask.width = size; mask.height = size;
    const mctx = mask.getContext('2d');
    const mimg = mctx.createImageData(size, size);
    for (let i = 0; i < plane; i++) {
      let v = raw[i];
      if (cfg.post === 'minmax') v = (v - mn) / range;
      else if (cfg.post === 'sigmoid') v = 1 / (1 + Math.exp(-v));
      if (v < 0) v = 0; else if (v > 1) v = 1;
      const o = i * 4;
      mimg.data[o] = 255; mimg.data[o + 1] = 255; mimg.data[o + 2] = 255;
      mimg.data[o + 3] = Math.round(v * 255);
    }
    mctx.putImageData(mimg, 0, 0);

    const bigMask = document.createElement('canvas');
    bigMask.width = sw; bigMask.height = sh;
    const bctx = bigMask.getContext('2d');
    bctx.imageSmoothingEnabled = true; bctx.imageSmoothingQuality = 'high';
    bctx.drawImage(mask, 0, 0, sw, sh);

    const outCanvas = document.createElement('canvas');
    outCanvas.width = sw; outCanvas.height = sh;
    const octx = outCanvas.getContext('2d');
    octx.drawImage(img, 0, 0);
    octx.globalCompositeOperation = 'destination-in';
    octx.drawImage(bigMask, 0, 0);
    octx.globalCompositeOperation = 'source-over';

    const blob = await new Promise((resolve, reject) => {
      outCanvas.toBlob((b) => (b ? resolve(b) : reject(new Error('toBlob failed'))), 'image/png');
    });
    const qs = [
      'infer=' + Math.round(t4 - t3),
      'session=' + Math.round(t2 - t1),
      'load=' + Math.round(t1 - t0),
      'total=' + Math.round(performance.now() - t0),
    ].join('&');
    const res = await fetch('/result?' + qs, { method: 'POST', body: blob });
    if (!res.ok) throw new Error('result upload HTTP ' + res.status);
  } catch (e) {
    await postError(e);
  }
})();
