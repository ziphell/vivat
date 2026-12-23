/**
 * Built-in Motion components — small deterministic references shipped with the app.
 *
 * Referenced in TLML as `<motion component="builtin/<id>">`; no files need to live in the
 * timeline bundle. Each source is a classic script that registers `CraftMotion.define` and can
 * also be read in `examples/motion/` for a file-based starting point.
 */

import type { MotionComponentManifest, MotionComponentSource } from './motion-component.ts'

const TITLE_RISE_MANIFEST: MotionComponentManifest = {
  version: 1,
  three: false,
  fontFamily: 'noto-sans-sc',
  defaultDuration: 4,
  defaultBox: { x: 0.08, y: 0.2, w: 0.84, h: 0.5 },
  contentParams: [
    { key: 'headline', label: '主文案', type: 'string', default: '蓝蝶' },
    { key: 'subline', label: '副文案', type: 'string', default: '轻一点，快一点' },
    { key: 'accent', label: '主色', type: 'color', default: '#3b82f6' },
  ],
  params: [
    { key: 'rise', label: '上移幅度', type: 'number', min: 0, max: 120, step: 4, default: 36 },
  ],
}

const TITLE_RISE_CODE = `
window.CraftMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.params = params
    this.family = host.fontFamily
    if (!this.family) throw new Error('project font is not loaded for this motion component')
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    const W = this.width
    const H = this.height
    const params = this.params
    const clamp = (v) => Math.min(1, Math.max(0, v))
    ctx.clearRect(0, 0, W, H)
    const duration = 4
    const enter = clamp(time / 0.8)
    const leave = clamp((time - (duration - 0.6)) / 0.6)
    const progress = 1 - Math.pow(1 - enter, 3)
    const offset = (1 - progress) * (params.rise ?? 36)
    const alpha = progress * (1 - leave)
    const family = this.family
    ctx.save()
    ctx.globalAlpha = alpha
    ctx.fillStyle = String(params.accent ?? '#3b82f6')
    ctx.fillRect(W * 0.08, H * 0.52 + offset, W * 0.12, 6)
    ctx.fillStyle = '#ffffff'
    ctx.textBaseline = 'alphabetic'
    ctx.font = '600 ' + Math.round(H * 0.14) + 'px ' + family
    ctx.fillText(String(params.headline ?? ''), W * 0.08, H * 0.46 + offset)
    ctx.globalAlpha = alpha * 0.72
    ctx.font = Math.round(H * 0.055) + 'px ' + family
    ctx.fillText(String(params.subline ?? ''), W * 0.085, H * 0.62 + offset)
    ctx.restore()
  },
  dispose() {},
})
`

const GLASS_CARD_MANIFEST: MotionComponentManifest = {
  version: 1,
  three: true,
  fontFamily: 'noto-sans-sc',
  defaultDuration: 5,
  defaultBox: { x: 0.25, y: 0.22, w: 0.5, h: 0.5 },
  contentParams: [
    { key: 'title', label: '卡片标题', type: 'string', default: 'Glass' },
    { key: 'accent', label: '强调色', type: 'color', default: '#38bdf8' },
  ],
  params: [
    { key: 'spin', label: '旋转速度', type: 'number', min: 0, max: 2, step: 0.1, default: 0.8 },
  ],
}

const GLASS_CARD_CODE = `
(function () {
  function accentRgba(hex, alpha) {
    const s = String(hex || '#38bdf8').replace('#', '')
    const full = s.length === 3 ? s.split('').map(function (c) { return c + c }).join('') : s
    const n = parseInt(full, 16)
    if (!isFinite(n) || full.length !== 6) return 'rgba(56,189,248,' + alpha + ')'
    return 'rgba(' + ((n >> 16) & 255) + ',' + ((n >> 8) & 255) + ',' + (n & 255) + ',' + alpha + ')'
  }

  function roundedShape(T, w, h, r) {
    const s = new T.Shape()
    const x = -w / 2, y = -h / 2
    const rr = Math.min(r, w / 2, h / 2)
    s.moveTo(x + rr, y)
    s.lineTo(x + w - rr, y)
    s.quadraticCurveTo(x + w, y, x + w, y + rr)
    s.lineTo(x + w, y + h - rr)
    s.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    s.lineTo(x + rr, y + h)
    s.quadraticCurveTo(x, y + h, x, y + h - rr)
    s.lineTo(x, y + rr)
    s.quadraticCurveTo(x, y, x + rr, y)
    return s
  }

  function roundRectPath(ctx, x, y, w, h, r) {
    const rr = Math.min(r, w / 2, h / 2)
    ctx.beginPath()
    ctx.moveTo(x + rr, y)
    ctx.lineTo(x + w - rr, y)
    ctx.quadraticCurveTo(x + w, y, x + w, y + rr)
    ctx.lineTo(x + w, y + h - rr)
    ctx.quadraticCurveTo(x + w, y + h, x + w - rr, y + h)
    ctx.lineTo(x + rr, y + h)
    ctx.quadraticCurveTo(x, y + h, x, y + h - rr)
    ctx.lineTo(x, y + rr)
    ctx.quadraticCurveTo(x, y, x + rr, y)
    ctx.closePath()
  }

  function faceTexture(T, text, accent, family, aspect) {
    const cw = 1024
    const ch = Math.round(cw / aspect)
    const canvas = new OffscreenCanvas(cw, ch)
    const ctx = canvas.getContext('2d')
    const pad = Math.round(cw * 0.035)
    const radius = Math.round(cw * 0.075)
    ctx.clearRect(0, 0, cw, ch)

    // frosted glass body: soft white top-left, accent glow bottom-right
    const base = ctx.createLinearGradient(0, 0, cw, ch)
    base.addColorStop(0, 'rgba(255,255,255,0.34)')
    base.addColorStop(0.45, 'rgba(255,255,255,0.10)')
    base.addColorStop(1, 'rgba(255,255,255,0.04)')
    roundRectPath(ctx, pad, pad, cw - pad * 2, ch - pad * 2, radius)
    ctx.fillStyle = base
    ctx.fill()

    ctx.save()
    roundRectPath(ctx, pad, pad, cw - pad * 2, ch - pad * 2, radius)
    ctx.clip()
    const glow = ctx.createRadialGradient(cw * 0.82, ch * 0.86, 10, cw * 0.82, ch * 0.86, cw * 0.78)
    glow.addColorStop(0, accentRgba(accent, 0.62))
    glow.addColorStop(0.55, accentRgba(accent, 0.18))
    glow.addColorStop(1, accentRgba(accent, 0))
    ctx.fillStyle = glow
    ctx.fillRect(0, 0, cw, ch)

    // diagonal glass sheen
    const sheen = ctx.createLinearGradient(cw * 0.1, 0, cw * 0.6, ch)
    sheen.addColorStop(0, 'rgba(255,255,255,0)')
    sheen.addColorStop(0.42, 'rgba(255,255,255,0.20)')
    sheen.addColorStop(0.55, 'rgba(255,255,255,0.03)')
    sheen.addColorStop(1, 'rgba(255,255,255,0)')
    ctx.fillStyle = sheen
    ctx.beginPath()
    ctx.moveTo(cw * 0.16, 0)
    ctx.lineTo(cw * 0.44, 0)
    ctx.lineTo(cw * 0.04, ch)
    ctx.lineTo(cw * -0.24, ch)
    ctx.closePath()
    ctx.fill()
    ctx.restore()

    // glowing rim
    roundRectPath(ctx, pad, pad, cw - pad * 2, ch - pad * 2, radius)
    ctx.lineWidth = Math.max(3, cw * 0.006)
    const rim = ctx.createLinearGradient(0, 0, cw, ch)
    rim.addColorStop(0, 'rgba(255,255,255,0.90)')
    rim.addColorStop(0.45, 'rgba(255,255,255,0.26)')
    rim.addColorStop(0.7, accentRgba(accent, 0.55))
    rim.addColorStop(1, 'rgba(255,255,255,0.70)')
    ctx.strokeStyle = rim
    ctx.stroke()

    // centered title (shrinks to fit)
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    let fontSize = Math.round(ch * 0.27)
    ctx.font = '700 ' + fontSize + 'px ' + family
    const maxW = cw - pad * 2 - cw * 0.18
    const title = String(text ?? '')
    while (title.length > 1 && ctx.measureText(title).width > maxW && fontSize > 24) {
      fontSize = Math.round(fontSize * 0.92)
      ctx.font = '700 ' + fontSize + 'px ' + family
    }
    ctx.shadowColor = 'rgba(0,0,0,0.32)'
    ctx.shadowBlur = Math.round(fontSize * 0.18)
    ctx.shadowOffsetY = Math.round(fontSize * 0.05)
    ctx.fillStyle = '#ffffff'
    ctx.fillText(title, cw / 2, ch * 0.42)
    ctx.shadowColor = 'transparent'
    ctx.shadowBlur = 0
    ctx.shadowOffsetY = 0

    // accent underline
    const textW = ctx.measureText(title).width
    const barW = Math.min(cw * 0.26, Math.max(cw * 0.14, textW * 0.45))
    const barH = Math.max(6, Math.round(ch * 0.03))
    roundRectPath(ctx, cw / 2 - barW / 2, ch * 0.64, barW, barH, barH / 2)
    ctx.fillStyle = accent
    ctx.fill()

    // footer dots
    ctx.fillStyle = 'rgba(255,255,255,0.55)'
    for (let i = -1; i <= 1; i++) {
      ctx.beginPath()
      ctx.arc(cw / 2 + i * cw * 0.028, ch * 0.78, Math.max(3, cw * 0.006), 0, Math.PI * 2)
      ctx.fill()
    }

    const texture = new T.CanvasTexture(canvas)
    if ('SRGBColorSpace' in T) texture.colorSpace = T.SRGBColorSpace
    texture.needsUpdate = true
    return texture
  }

  window.CraftMotion.define({
    async mount(host, params) {
      const T = host.THREE ?? (typeof THREE !== 'undefined' ? THREE : null)
      if (!T) throw new Error('timeline-three.js is missing; run timeline_tool preview to copy it')
      this.T = T
      this.width = host.width
      this.height = host.height
      this.params = params
      this.family = host.fontFamily
      if (!this.family) throw new Error('project font is not loaded for this motion component')
      const accent = String(params.accent ?? '#38bdf8')

      const renderer = new T.WebGLRenderer({ canvas: host.canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
      renderer.setPixelRatio(1)
      renderer.setSize(host.width, host.height, false)
      renderer.setClearColor(0x000000, 0)
      this.renderer = renderer

      const scene = new T.Scene()
      const aspect = host.width / host.height
      // keep the whole card inside the frame for landscape and portrait timelines
      const cameraZ = Math.max(2.7, 3.9 / Math.max(0.2, aspect))
      const camera = new T.PerspectiveCamera(38, aspect, 0.1, 100)
      camera.position.set(0, 0, cameraZ)
      this.scene = scene
      this.camera = camera

      const group = new T.Group()
      scene.add(group)
      this.group = group
      this.disposables = []
      this.fades = []

      const W = 2.2
      const H = 1.35
      const D = 0.12
      const shape = roundedShape(T, W, H, 0.16)
      const geometry = new T.ExtrudeGeometry(shape, {
        depth: D,
        bevelEnabled: true,
        bevelThickness: 0.035,
        bevelSize: 0.035,
        bevelSegments: 3,
        curveSegments: 12,
        steps: 1,
      })
      geometry.translate(0, 0, -D / 2)
      const bodyMaterial = new T.MeshStandardMaterial({
        color: new T.Color(accent),
        emissive: new T.Color(accent),
        emissiveIntensity: 0.22,
        roughness: 0.18,
        metalness: 0.12,
        transparent: true,
        opacity: 0.58,
      })
      const body = new T.Mesh(geometry, bodyMaterial)
      group.add(body)
      this.disposables.push(geometry, bodyMaterial)
      this.fades.push({ material: bodyMaterial, base: 0.58 })

      const texture = faceTexture(T, params.title, accent, this.family, W / H)
      const faceGeometry = new T.PlaneGeometry(W, H)
      const faceMaterial = new T.MeshBasicMaterial({ map: texture, transparent: true, depthWrite: false, toneMapped: false })
      const face = new T.Mesh(faceGeometry, faceMaterial)
      face.position.z = D / 2 + 0.045
      face.renderOrder = 2
      group.add(face)
      this.disposables.push(texture, faceGeometry, faceMaterial)
      this.fades.push({ material: faceMaterial, base: 1 })

      const backMaterial = faceMaterial.clone()
      backMaterial.map = texture
      const back = new T.Mesh(faceGeometry, backMaterial)
      back.rotation.y = Math.PI
      back.position.z = -(D / 2 + 0.045)
      back.renderOrder = 2
      group.add(back)
      this.disposables.push(backMaterial)
      this.fades.push({ material: backMaterial, base: 1 })

      const key = new T.DirectionalLight(0xffffff, 2.0)
      key.position.set(3, 4, 5)
      scene.add(key)
      const rimLight = new T.DirectionalLight(new T.Color(accent), 1.4)
      rimLight.position.set(-3, -2, 4)
      scene.add(rimLight)
      scene.add(new T.AmbientLight(0xffffff, 0.75))
    },
    renderFrame(time) {
      const clamp = function (v) { return Math.min(1, Math.max(0, v)) }
      const enter = clamp(time / 0.8)
      const ease = 1 - Math.pow(1 - enter, 3)
      const speed = this.params.spin ?? 0.8
      this.group.rotation.y = Math.sin(time * speed) * 0.42 + (1 - ease) * 0.55
      this.group.rotation.x = Math.sin(time * speed * 0.7) * 0.14
      this.group.position.y = Math.sin(time * speed * 0.85) * 0.08
      this.group.scale.setScalar(0.78 + ease * 0.22)
      for (const entry of this.fades ?? []) entry.material.opacity = entry.base * ease
      this.renderer.render(this.scene, this.camera)
    },
    dispose() {
      for (const item of this.disposables ?? []) {
        if (item && typeof item.dispose === 'function') item.dispose()
      }
      this.disposables = []
      this.fades = []
      this.renderer?.dispose?.()
      this.renderer = null
    },
  })
})()
`

const BUILTIN_SOURCES: Record<string, MotionComponentSource> = {
  'builtin/title-rise': { manifest: TITLE_RISE_MANIFEST, code: TITLE_RISE_CODE },
  'builtin/glass-card-three': { manifest: GLASS_CARD_MANIFEST, code: GLASS_CARD_CODE },
}

/** All built-in component ids, sorted for stable listings. */
export const BUILTIN_MOTION_IDS: readonly string[] = Object.keys(BUILTIN_SOURCES).sort()

/** Manifests for every built-in component (keyed by `builtin/<id>`). */
export function builtinMotionManifests(): Record<string, MotionComponentManifest> {
  const manifests: Record<string, MotionComponentManifest> = {}
  for (const [id, source] of Object.entries(BUILTIN_SOURCES)) manifests[id] = source.manifest
  return manifests
}

/** The source for one built-in id, or null when this id is a project component. */
export function builtinMotionSource(id: string): MotionComponentSource | null {
  const source = BUILTIN_SOURCES[id]
  return source ? { manifest: source.manifest, code: source.code } : null
}
