// vivat local embedding page: EmbeddingGemma 2 (q4 ONNX, text + vision towers)
// on onnxruntime-web WebGPU inside the render host browser.
//
// Source file; bundled with esbuild (together with @huggingface/transformers
// 4.3.1 and its pinned onnxruntime-web 1.31.0-dev WebGPU build) into
// app.bundle.js:
//   esbuild app.src.js --bundle --format=esm --minify \
//     --outfile=app.bundle.js
//
// Flow: GET /job -> {model, dim, texts[], images[url]} -> embed ->
// POST /result {vectors, dim, timings}. Images are encoded one at a time
// (batching images balloons memory); vectors are truncated to `dim` (MRL) and
// L2-normalized.
import { env, AutoConfig, AutoModel, AutoProcessor, RawImage } from '@huggingface/transformers';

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
    if (!navigator.gpu) {
      throw new Error('WebGPU is not available in this Chromium: the q4 embedding model requires the WebGPU execution provider');
    }
    const adapter = await navigator.gpu.requestAdapter();
    if (!adapter) {
      throw new Error('WebGPU adapter unavailable in this Chromium: the q4 embedding model cannot run on the WASM execution provider');
    }

    const job = await (await fetch('/job')).json();
    const t0 = performance.now();

    env.allowRemoteModels = false;
    env.allowLocalModels = true;
    env.localModelPath = '/models/';
    env.backends.onnx.wasm.wasmPaths = '/ort/';
    env.backends.onnx.wasm.numThreads = Math.max(1, Math.min(8, navigator.hardwareConcurrency || 4));

    const config = await AutoConfig.from_pretrained(job.model);
    // The text+vision mirror has no audio encoder; clear audio_config so the
    // loader does not look for audio_encoder_q4.* files.
    config.audio_config = null;
    const model = await AutoModel.from_pretrained(job.model, {
      config,
      dtype: { model: 'q4', vision_encoder: 'q4' },
      device: 'webgpu',
    });
    const processor = await AutoProcessor.from_pretrained(job.model);
    const tLoaded = performance.now();

    const dim = job.dim || 256;
    const normalize = (row) => {
      const n = Math.min(dim, row.length);
      const v = new Array(n);
      let s = 0;
      for (let i = 0; i < n; i++) {
        v[i] = row[i];
        s += row[i] * row[i];
      }
      const inv = 1 / (Math.sqrt(s) || 1);
      for (let i = 0; i < n; i++) v[i] *= inv;
      return v;
    };

    const vectors = [];
    const texts = job.texts || [];
    const batch = job.batch || 32;
    for (let i = 0; i < texts.length; i += batch) {
      const slice = texts.slice(i, i + batch);
      const out = await model(await processor(slice));
      for (const row of out.sentence_embedding.tolist()) vectors.push(normalize(row));
    }
    for (const url of job.images || []) {
      const img = await RawImage.read(url);
      const out = await model(await processor(null, [[img]]));
      vectors.push(normalize(out.sentence_embedding.tolist()[0]));
    }
    const tEnd = performance.now();
    await post('/result', {
      ok: true,
      dim,
      vectors,
      timings: {
        loadMs: Math.round(tLoaded - t0),
        inferMs: Math.round(tEnd - tLoaded),
        totalMs: Math.round(performance.now() - t0),
      },
    });
  } catch (e) {
    await fail(e);
  }
})();
