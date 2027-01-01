/**
 * Timeline filmstrips: one small strip of frames per media source, decoded in the browser.
 *
 * Modeled on Craft's editor filmstrip session
 * (craft-agents-oss apps/electron/src/renderer/components/edit/filmstrip.ts):
 *
 * - A session belongs to one editor mount and is disposed with it (hidden <video>, blob URLs and
 *   cache), so reopening after a media file was overwritten extracts its frames again instead of
 *   showing the old pictures for the life of the page. Nothing here is a global path-keyed cache.
 * - Sources are extracted one at a time in creation order, so a timeline with many clips never
 *   opens a decoder per source. Pending and failed sources are remembered: a source the browser
 *   cannot decode is not asked again for RETRY_COOLDOWN_MS.
 * - Decoded frames live in a small LRU of blob URLs (MAX_CACHED_SOURCES); evicting or disposing
 *   revokes them.
 * - Completions are batched into one notification per animation frame; subscribers (the editor)
 *   bump a version and re-read the picks.
 *
 * Craft extracts in a Worker with MediaBunny/WebCodecs and keeps a hidden-<video> seek as its
 * fallback. vivat's web bundle carries no MediaBunny, so the fallback path is the only path: seek
 * a hidden muted <video> over the same ranged media URL the preview uses (`/api/media` and
 * `/api/assets/<id>/blob` both answer Range through http.ServeContent), draw each frame into a
 * small canvas and keep it as a JPEG blob URL. Remote `https:` sources are skipped by the caller —
 * reading a frame back out of a canvas needs CORS the host does not promise.
 */

export interface FilmstripFrame {
  /** Source seconds of the decoded frame. */
  at: number
  /** Blob URL an `<img>` can show. */
  src: string
}

export interface Filmstrip {
  duration: number
  frames: FilmstripFrame[]
}

interface ExtractJob {
  key: string
  url: string
}

const FRAME_COUNT = 12
const FRAME_MAX_EDGE = 128
const FRAME_QUALITY = 0.6
const MAX_CACHED_SOURCES = 48
const RETRY_COOLDOWN_MS = 10_000
const LOAD_TIMEOUT_MS = 5_000
const SEEK_TIMEOUT_MS = 1_200

export interface FilmstripSession {
  /** The cached strip for a source, or null while it is being extracted. */
  get(key: string, url: string): Filmstrip | null
  /** Subscribe to strip completions (batched per animation frame). */
  subscribe(listener: () => void): () => void
  dispose(): void
}

function revokeFrames(strip: Filmstrip | undefined): void {
  for (const frame of strip?.frames ?? []) {
    if (frame.src.startsWith('blob:')) URL.revokeObjectURL(frame.src)
  }
}

export function createFilmstripSession(): FilmstripSession {
  const cache = new Map<string, Filmstrip>()
  const queue: ExtractJob[] = []
  const pending = new Set<string>()
  const failedAt = new Map<string, number>()
  const listeners = new Set<() => void>()
  let active: ExtractJob | null = null
  let notifyQueued = false
  let disposed = false

  /** Coalesce completions into one React update per animation frame. */
  const notify = (): void => {
    if (disposed || notifyQueued) return
    notifyQueued = true
    const flush = (): void => {
      notifyQueued = false
      if (disposed) return
      for (const listener of [...listeners]) {
        try {
          listener()
        } catch {
          /* one subscriber must not stop the rest */
        }
      }
    }
    if (typeof requestAnimationFrame === 'function') requestAnimationFrame(flush)
    else queueMicrotask(flush)
  }

  const remember = (key: string, strip: Filmstrip): void => {
    if (disposed) {
      revokeFrames(strip)
      return
    }
    cache.delete(key)
    cache.set(key, strip)
    while (cache.size > MAX_CACHED_SOURCES) {
      const oldest = cache.keys().next().value as string | undefined
      if (oldest === undefined || oldest === key) break
      revokeFrames(cache.get(oldest))
      cache.delete(oldest)
    }
    notify()
  }

  const pump = (): void => {
    if (disposed || active || queue.length === 0) return
    const job = queue.shift()!
    active = job
    void extractStrip(job, () => disposed).then((strip) => {
      if (disposed) {
        revokeFrames(strip ?? undefined)
        return
      }
      pending.delete(job.key)
      if (strip) {
        failedAt.delete(job.key)
        remember(job.key, strip)
      } else {
        failedAt.set(job.key, Date.now())
      }
      if (active === job) active = null
      pump()
    })
  }

  const request = (key: string, url: string): void => {
    if (pending.has(key) || cache.has(key)) return
    pending.add(key)
    queue.push({ key, url })
    pump()
  }

  return {
    get(key: string, url: string): Filmstrip | null {
      if (disposed) return null
      const known = cache.get(key)
      if (known) {
        // Touch for LRU ordering.
        cache.delete(key)
        cache.set(key, known)
        return known
      }
      const failed = failedAt.get(key)
      if (failed !== undefined && Date.now() - failed < RETRY_COOLDOWN_MS) return null
      request(key, url)
      return null
    },
    subscribe(listener: () => void): () => void {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
    dispose(): void {
      if (disposed) return
      disposed = true
      listeners.clear()
      queue.length = 0
      pending.clear()
      failedAt.clear()
      active = null
      for (const strip of cache.values()) revokeFrames(strip)
      cache.clear()
    },
  }
}

/** Choose up to six frame URLs covering `[inPoint, inPoint + duration)` of the source. */
export function filmstripPicks(strip: Filmstrip, inPoint: number, duration: number): string[] {
  const { frames, duration: total } = strip
  if (frames.length === 0 || !(total > 0)) return []
  if (frames.length === 1) return [frames[0]!.src]
  const start = Math.max(0, Math.min(total, inPoint))
  const span = Math.max(0.05, Math.min(total - start, duration))
  const samples = Math.max(2, Math.min(6, frames.length))
  const picks: string[] = []
  for (let index = 0; index < samples; index += 1) {
    const time = Math.min(total - 0.001, start + ((index + 0.5) / samples) * span)
    let best = frames[0]!
    let bestDistance = Math.abs(best.at - time)
    for (const frame of frames) {
      const distance = Math.abs(frame.at - time)
      if (distance < bestDistance) {
        best = frame
        bestDistance = distance
      }
    }
    if (picks[picks.length - 1] !== best.src) picks.push(best.src)
  }
  return picks.length > 0 ? picks : [frames[0]!.src]
}

function cleanupVideo(video: HTMLVideoElement): void {
  try {
    video.pause()
    video.removeAttribute('src')
    video.load()
  } catch {
    /* already torn down */
  }
  video.remove()
}

function loadVideo(
  video: HTMLVideoElement,
  url: string,
): Promise<{ duration: number; width: number; height: number } | null> {
  return new Promise((resolve) => {
    let settled = false
    const finish = (value: { duration: number; width: number; height: number } | null): void => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      video.removeEventListener('loadeddata', ready)
      video.removeEventListener('error', failed)
      resolve(value)
    }
    const ready = (): void => {
      const duration = Number.isFinite(video.duration) ? video.duration : 0
      if (!(duration > 0) || !video.videoWidth || !video.videoHeight) return finish(null)
      finish({ duration, width: video.videoWidth, height: video.videoHeight })
    }
    const failed = (): void => finish(null)
    const timer = setTimeout(() => finish(null), LOAD_TIMEOUT_MS)
    video.addEventListener('loadeddata', ready)
    video.addEventListener('error', failed)
    video.src = url
    video.load()
  })
}

function seekTo(video: HTMLVideoElement, at: number): Promise<boolean> {
  return new Promise((resolve) => {
    let settled = false
    const done = (ok: boolean): void => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      video.removeEventListener('seeked', onSeeked)
      video.removeEventListener('error', onError)
      resolve(ok)
    }
    const onSeeked = (): void => done(true)
    const onError = (): void => done(false)
    const timer = setTimeout(() => done(false), SEEK_TIMEOUT_MS)
    video.addEventListener('seeked', onSeeked)
    video.addEventListener('error', onError)
    try {
      video.currentTime = at
    } catch {
      done(false)
    }
  })
}

function canvasBlob(canvas: HTMLCanvasElement): Promise<Blob | null> {
  return new Promise((resolve) => {
    try {
      canvas.toBlob((blob) => resolve(blob), 'image/jpeg', FRAME_QUALITY)
    } catch {
      resolve(null)
    }
  })
}

async function extractStrip(job: ExtractJob, isDisposed: () => boolean): Promise<Filmstrip | null> {
  const video = document.createElement('video')
  video.muted = true
  video.playsInline = true
  video.preload = 'auto'
  video.style.cssText =
    'position:fixed;left:-9999px;top:-9999px;width:2px;height:2px;opacity:0;pointer-events:none'
  document.body.appendChild(video)
  const frames: FilmstripFrame[] = []
  /** True once the frames belong to a strip the caller will remember (not revoked below). */
  let kept = false
  try {
    const meta = await loadVideo(video, job.url)
    if (!meta || isDisposed()) return null
    const { duration, width, height } = meta
    const scale = Math.min(1, FRAME_MAX_EDGE / Math.max(width, height))
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(2, Math.round(width * scale))
    canvas.height = Math.max(2, Math.round(height * scale))
    const ctx = canvas.getContext('2d')
    if (!ctx) return null

    for (let index = 0; index < FRAME_COUNT; index += 1) {
      if (isDisposed()) return null
      const at = Math.min(Math.max(0, duration - 0.001), (duration * (index + 0.5)) / FRAME_COUNT)
      if (!(await seekTo(video, at))) continue
      if (isDisposed()) return null
      if (video.readyState < 2 || !video.videoWidth || !video.videoHeight) continue
      try {
        ctx.drawImage(video, 0, 0, canvas.width, canvas.height)
        const blob = await canvasBlob(canvas)
        if (!blob || isDisposed()) continue
        frames.push({ at, src: URL.createObjectURL(blob) })
      } catch {
        /* this sample failed; later ones may still decode */
      }
    }
    if (frames.length === 0) return null
    kept = true
    return { duration, frames }
  } catch {
    return null
  } finally {
    cleanupVideo(video)
    // A strip nobody will remember (failed or disposed mid-way) must not leak its blob URLs.
    if (!kept) revokeFrames({ duration: 0, frames })
  }
}
