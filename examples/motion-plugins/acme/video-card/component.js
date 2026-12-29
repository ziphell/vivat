// acme/video-card — example vivat motion plugin (Canvas2D, deterministic).
// Pass `video` (asset:<id>, plugin-relative file, or URL) and/or `image`; the frame is drawn
// into a rounded card with a caption strip. `host.videoFrame(ref, time)` returns an ImageBitmap
// of the video frame at the overlay's local time (or null when it cannot be decoded).
window.TimelineMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.host = host
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
    this.image = null
    if (params.image && typeof host.loadImage === 'function') {
      try {
        this.image = await host.loadImage(String(params.image))
      } catch (_) {
        this.image = null
      }
    }
    this.videoRef = String(params.video ?? '').trim()
  },
  async renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const p = this.params
    const family = this.family
    const clamp = function (v) {
      return Math.min(1, Math.max(0, v))
    }
    const easeOut = function (t) {
      return 1 - Math.pow(1 - t, 3)
    }
    ctx.clearRect(0, 0, W, H)
    const accent = String(p.accent ?? '#f472b6')
    const mode = String(p.mode ?? 'float')
    const dur = Math.max(0.2, Number(p.duration ?? 0.9))
    const enter = easeOut(clamp(time / dur))
    let media = null
    if (this.videoRef && this.host && typeof this.host.videoFrame === 'function') {
      try {
        media = await this.host.videoFrame(this.videoRef, time)
      } catch (_) {
        media = null
      }
    }
    if (!media) media = this.image
    const pad = Math.min(W, H) * 0.07
    const cw = W - pad * 2
    const ch = H - pad * 2
    const cx = W / 2
    const cy = H / 2
    const scale = mode === 'zoom' ? (0.78 + 0.22 * enter) * (1 + 0.02 * Math.sin(time * 1.6)) : 0.82 + 0.18 * enter
    ctx.save()
    ctx.globalAlpha = enter
    ctx.translate(cx, cy + Math.sin(time * 1.5) * H * 0.008)
    ctx.rotate(mode === 'float' ? Math.sin(time * 0.9) * 0.012 : 0)
    ctx.scale(scale, scale)
    ctx.translate(-cx, -cy)
    ctx.shadowColor = 'rgba(0,0,0,0.45)'
    ctx.shadowBlur = H * 0.05
    ctx.shadowOffsetY = H * 0.02
    ctx.fillStyle = '#0b1220'
    ctx.beginPath()
    ctx.roundRect(pad, pad, cw, ch, Math.min(W, H) * 0.045)
    ctx.fill()
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.shadowOffsetY = 0
    ctx.save()
    ctx.beginPath()
    ctx.roundRect(pad, pad, cw, ch, Math.min(W, H) * 0.045)
    ctx.clip()
    if (media && media.width && media.height) {
      const fit = Math.max(cw / media.width, ch / media.height)
      const dw = media.width * fit
      const dh = media.height * fit
      ctx.drawImage(media, pad + (cw - dw) / 2, pad + (ch - dh) / 2, dw, dh)
    } else {
      const g = ctx.createLinearGradient(pad, pad, pad + cw, pad + ch)
      g.addColorStop(0, '#1e293b')
      g.addColorStop(1, accent)
      ctx.fillStyle = g
      ctx.fillRect(pad, pad, cw, ch)
      ctx.fillStyle = 'rgba(255,255,255,0.85)'
      ctx.font = '700 ' + Math.round(H * 0.06) + 'px ' + family
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText('ACME VIDEO CARD', cx, cy)
    }
    // caption strip
    const stripH = Math.max(48, ch * 0.16)
    const sy = pad + ch - stripH
    const sg = ctx.createLinearGradient(0, sy, 0, pad + ch)
    sg.addColorStop(0, 'rgba(2,6,23,0)')
    sg.addColorStop(1, 'rgba(2,6,23,0.82)')
    ctx.fillStyle = sg
    ctx.fillRect(pad, sy, cw, stripH)
    const title = String(p.title ?? '').trim()
    if (title) {
      const ts = Math.max(16, Math.round(stripH * 0.38))
      ctx.font = '800 ' + ts + 'px ' + family
      ctx.fillStyle = '#ffffff'
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      ctx.fillText(title, pad + stripH * 0.35, sy + stripH * 0.58)
    }
    ctx.fillStyle = accent
    ctx.beginPath()
    ctx.roundRect(pad + stripH * 0.35, sy + stripH * 0.82, Math.min(cw * 0.2, stripH * 1.2), Math.max(3, stripH * 0.05), 3)
    ctx.fill()
    ctx.restore()
    ctx.lineWidth = Math.max(1.5, Math.min(W, H) * 0.003)
    ctx.strokeStyle = 'rgba(255,255,255,0.2)'
    ctx.beginPath()
    ctx.roundRect(pad, pad, cw, ch, Math.min(W, H) * 0.045)
    ctx.stroke()
    ctx.restore()
    if (media && media !== this.image && typeof media.close === 'function') media.close()
  },
  dispose() {
    if (this.image && typeof this.image.close === 'function') this.image.close()
    this.image = null
  },
})
