(() => {
  const clamp01 = (v) => (v < 0 ? 0 : v > 1 ? 1 : v)
  const round4 = (v) => Math.round(v * 10000) / 10000

  window.__motionReady = true

  window.__analyze = async (cfg) => {
    const video = document.createElement('video')
    video.muted = true
    video.playsInline = true
    video.preload = 'auto'
    video.style.display = 'none'
    document.body.appendChild(video)

    const failed = new Promise((_, reject) => {
      video.addEventListener('error', () => {
        const code = video.error ? video.error.code : 0
        reject(new Error('this browser cannot decode the recording (media error ' + code + ')'))
      }, { once: true })
    })

    video.src = cfg.mediaUrl
    try {
      await Promise.race([
        new Promise((resolve) => video.addEventListener('loadedmetadata', resolve, { once: true })),
        new Promise((_, reject) => setTimeout(() => reject(new Error('the recording did not load in time')), 30000)),
        failed,
      ])
    } catch (err) {
      return JSON.stringify({ ok: false, error: String((err && err.message) || err) })
    }

    const width = video.videoWidth
    const height = video.videoHeight
    if (!width || !height) {
      return JSON.stringify({ ok: false, error: 'the recording reports no picture size' })
    }

    let durationMs = Math.round(video.duration * 1000)
    if (!Number.isFinite(durationMs)) {
      await new Promise((resolve) => {
        const done = () => {
          video.removeEventListener('durationchange', done)
          clearTimeout(timeout)
          resolve(true)
        }
        const timeout = setTimeout(done, 5000)
        video.addEventListener('durationchange', done)
        try {
          video.currentTime = 1e101
        } catch {
          done()
        }
      })
      durationMs = Math.round(video.duration * 1000)
    }
    if (!Number.isFinite(durationMs)) {
      return JSON.stringify({ ok: false, error: 'the recording does not say how long it is' })
    }
    if (durationMs <= 0) {
      return JSON.stringify({ ok: false, error: 'the recording is empty' })
    }

    const edge = cfg.maxEdge > 0 ? cfg.maxEdge : 256
    let canvasWidth = width
    let canvasHeight = height
    if (Math.max(width, height) > edge) {
      const scale = edge / Math.max(width, height)
      canvasWidth = Math.max(2, Math.round(width * scale))
      canvasHeight = Math.max(2, Math.round(height * scale))
    }
    const canvas = document.createElement('canvas')
    canvas.width = canvasWidth
    canvas.height = canvasHeight
    const context = canvas.getContext('2d')

    const fps = cfg.fps > 0 ? Math.min(10, Math.max(0.1, cfg.fps)) : 5
    const step = Math.max(50, Math.round(1000 / fps))
    const ceiling = Math.max(10, Math.min(1000, Math.round(cfg.maxSamples || 600)))
    const threshold = cfg.threshold > 0 ? Math.min(1, cfg.threshold) : 0.3
    const rangeStart = Math.max(0, Math.min(cfg.fromMs || 0, durationMs))
    const rangeEnd = Math.max(rangeStart, Math.min(cfg.toMs || durationMs, durationMs))
    const span = Math.max(0, rangeEnd - rangeStart)
    const stride = Math.max(step, Math.ceil(span / ceiling) || step)

    const gw = canvasWidth >= canvasHeight ? 32 : Math.max(4, Math.round((32 * canvasWidth) / canvasHeight))
    const gh = canvasWidth >= canvasHeight ? Math.max(4, Math.round((32 * canvasHeight) / canvasWidth)) : 32

    const seek = (seconds) => new Promise((resolve) => {
      const done = () => {
        video.removeEventListener('seeked', done)
        resolve(true)
      }
      video.addEventListener('seeked', done)
      video.currentTime = Math.min(seconds, Math.max(0, (durationMs - 40) / 1000))
      setTimeout(done, 3000)
    })

    const featuresOf = (pixels) => {
      const total = canvasWidth * canvasHeight
      const gray = new Uint8Array(total)
      let brightSum = 0
      let redSum = 0
      let greenSum = 0
      let blueSum = 0
      for (let i = 0, p = 0; i < total; i += 1, p += 4) {
        const rp = pixels[p]
        const gp = pixels[p + 1]
        const bp = pixels[p + 2]
        const g = (rp * 77 + gp * 150 + bp * 29) >> 8
        gray[i] = g
        brightSum += g
        redSum += rp
        greenSum += gp
        blueSum += bp
      }
      const brightness = total ? brightSum / (255 * total) : 0
      const rgb = total
        ? [Math.round(redSum / total), Math.round(greenSum / total), Math.round(blueSum / total)]
        : [0, 0, 0]

      const hist = new Float64Array(128)
      let counted = 0
      const pixelStep = total > 40000 ? 2 : 1
      for (let i = 0, p = 0; i < total; i += 1, p += 4) {
        if (i % pixelStep !== 0) continue
        const r = pixels[p] / 255
        const g = pixels[p + 1] / 255
        const b = pixels[p + 2] / 255
        const max = Math.max(r, g, b)
        const min = Math.min(r, g, b)
        const d = max - min
        const s = max === 0 ? 0 : d / max
        const v = max
        let hb = 0
        if (s >= 0.15 && d > 1e-6) {
          let h = 0
          if (max === r) h = ((g - b) / d) % 6
          else if (max === g) h = (b - r) / d + 2
          else h = (r - g) / d + 4
          if (h < 0) h += 6
          hb = Math.floor((h * 8) / 6) % 8
        }
        const sb = Math.min(3, Math.floor(s * 4))
        const vb = Math.min(3, Math.floor(v * 4))
        hist[hb * 16 + sb * 4 + vb] += 1
        counted += 1
      }
      if (counted > 0) for (let i = 0; i < 128; i += 1) hist[i] /= counted

      const luma = new Float32Array(gw * gh)
      const counts = new Float32Array(gw * gh)
      for (let y = 0; y < canvasHeight; y += 1) {
        const gy = Math.min(gh - 1, Math.floor((y * gh) / canvasHeight))
        for (let x = 0; x < canvasWidth; x += 1) {
          const gx = Math.min(gw - 1, Math.floor((x * gw) / canvasWidth))
          const cell = gy * gw + gx
          luma[cell] += gray[y * canvasWidth + x]
          counts[cell] += 1
        }
      }
      for (let i = 0; i < luma.length; i += 1) if (counts[i] > 0) luma[i] /= counts[i]
      return { gray, brightness, rgb, hist, luma }
    }

    const madOf = (a, b) => {
      let sum = 0
      for (let i = 0; i < a.length; i += 1) sum += Math.abs(a[i] - b[i])
      return a.length ? clamp01(sum / (a.length * 255)) : 0
    }
    const histDistance = (a, b) => {
      let sum = 0
      for (let i = 0; i < a.length; i += 1) {
        const x = a[i]
        const y = b[i]
        if (x + y > 0) sum += ((x - y) * (x - y)) / (x + y)
      }
      return clamp01(sum * 0.5)
    }
    const ssimOf = (a, b) => {
      const w = Math.min(4, gw, gh)
      const windowStep = Math.max(1, Math.floor(w / 2))
      const C1 = 6.5025
      const C2 = 58.5225
      let total = 0
      let windows = 0
      for (let y = 0; y + w <= gh; y += windowStep) {
        for (let x = 0; x + w <= gw; x += windowStep) {
          let sumA = 0
          let sumB = 0
          let sumAA = 0
          let sumBB = 0
          let sumAB = 0
          for (let dy = 0; dy < w; dy += 1) {
            for (let dx = 0; dx < w; dx += 1) {
              const index = (y + dy) * gw + x + dx
              const va = a[index]
              const vb = b[index]
              sumA += va
              sumB += vb
              sumAA += va * va
              sumBB += vb * vb
              sumAB += va * vb
            }
          }
          const cnt = w * w
          const muA = sumA / cnt
          const muB = sumB / cnt
          const varA = Math.max(0, sumAA / cnt - muA * muA)
          const varB = Math.max(0, sumBB / cnt - muB * muB)
          const cov = sumAB / cnt - muA * muB
          total += ((2 * muA * muB + C1) * (2 * cov + C2)) / ((muA * muA + muB * muB + C1) * (varA + varB + C2))
          windows += 1
        }
      }
      return windows ? clamp01(total / windows) : 1
    }
    const alignedOf = (a, b) => {
      // Compare contrast-normalised luma so an exposure/lighting change while crossing a doorway
      // does not hide the fact that the same geometry moved coherently.
      const normalize = (g) => {
        let mean = 0
        for (let i = 0; i < g.length; i += 1) mean += g[i]
        mean /= Math.max(1, g.length)
        let variance = 0
        for (let i = 0; i < g.length; i += 1) {
          const d = g[i] - mean
          variance += d * d
        }
        const sd = Math.sqrt(variance / Math.max(1, g.length)) || 1
        const out = new Float32Array(g.length)
        for (let i = 0; i < g.length; i += 1) out[i] = (g[i] - mean) / sd
        return out
      }
      const na = normalize(a)
      const nb = normalize(b)
      let rawSum = 0
      for (let i = 0; i < na.length; i += 1) rawSum += Math.abs(na[i] - nb[i])
      const rawMad = rawSum / Math.max(1, na.length)
      if (rawMad < 0.02) return 1
      // Global pan + zoom search: a fast dolly through a doorway changes scale and framing, which a
      // small translation-only search cannot align. A cut or crossfade has no single pan/zoom that
      // maps one frame onto the other, so its residual stays close to rawMad.
      const cx = (gw - 1) / 2
      const cy = (gh - 1) / 2
      const maxShift = Math.max(2, Math.floor(Math.min(gw, gh) / 3))
      const scales = [0.55, 0.65, 0.75, 0.85, 0.95, 1, 1.08, 1.18, 1.3, 1.45, 1.65, 1.9]
      let best = rawMad
      for (const scale of scales) {
        const inv = 1 / scale
        for (let dy = -maxShift; dy <= maxShift; dy += 1) {
          for (let dx = -maxShift; dx <= maxShift; dx += 1) {
            if (scale === 1 && dx === 0 && dy === 0) continue
            let sum = 0
            let n = 0
            for (let y = 0; y < gh; y += 2) {
              const yy = Math.round(cy + (y - cy) * inv + dy)
              if (yy < 0 || yy >= gh) continue
              for (let x = 0; x < gw; x += 2) {
                const xx = Math.round(cx + (x - cx) * inv + dx)
                if (xx < 0 || xx >= gw) continue
                sum += Math.abs(na[yy * gw + xx] - nb[y * gw + x])
                n += 1
              }
            }
            if (n > 0) {
              const mad = sum / n
              if (mad < best) best = mad
            }
          }
        }
        if (best <= rawMad * 0.25) return clamp01(best / rawMad)
      }
      return clamp01(best / rawMad)
    }

    const times = []
    if (stride > step) {
      for (let i = 0; i < ceiling; i += 1) {
        times.push(rangeStart + (span * i) / Math.max(1, ceiling - 1))
      }
    } else {
      for (let t = rangeStart; t <= rangeEnd; t += stride) times.push(t)
      if (times.length && rangeEnd - times[times.length - 1] > Math.max(20, stride * 0.5)) {
        times.push(rangeEnd)
      }
    }

    const samples = []
    const steps = []
    let prev = null
    let prevMs = 0
    for (const at of times) {
      await seek(at / 1000)
      context.drawImage(video, 0, 0, canvasWidth, canvasHeight)
      const pixels = context.getImageData(0, 0, canvasWidth, canvasHeight).data
      const feature = featuresOf(pixels)
      const tMs = Math.round(video.currentTime * 1000)
      samples.push({ tMs, brightness: round4(feature.brightness), rgb: feature.rgb })
      if (prev) {
        steps.push({
          fromMs: prevMs,
          toMs: tMs,
          dtMs: Math.max(0, tMs - prevMs),
          mad: round4(madOf(prev.gray, feature.gray)),
          hist: round4(histDistance(prev.hist, feature.hist)),
          ssim: round4(ssimOf(prev.luma, feature.luma)),
          aligned: round4(alignedOf(prev.luma, feature.luma)),
        })
      }
      prev = feature
      prevMs = tMs
    }
    const firstMs = samples.length ? samples[0].tMs : rangeStart
    const lastMs = samples.length ? samples[samples.length - 1].tMs : rangeStart
    const actualFps = samples.length > 1 && lastMs > firstMs
      ? (1000 * (samples.length - 1)) / (lastMs - firstMs)
      : 1000 / stride
    const widened = stride > step
    return JSON.stringify({
      ok: true,
      durationMs,
      width,
      height,
      motion: {
        durationMs,
        requestedFps: 1000 / step,
        sampleFps: actualFps,
        threshold,
        truncated: widened,
        samples,
        steps,
      },
    })
  }
})()
