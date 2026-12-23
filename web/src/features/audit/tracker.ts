import { apiBase } from '@/lib/base-path'

interface AuditEvent {
  kind: 'page_view' | 'click'
  path: string
  target?: string
}

const MAX_BATCH = 20
const FLUSH_INTERVAL_MS = 2000
const FLUSH_TIMEOUT_MS = 1500
const MAX_QUEUE = 100

interface FlushOptions {
  preferBeacon?: boolean
}

let queue: AuditEvent[] = []
let flushTimer: ReturnType<typeof setTimeout> | null = null
let trackingStarted = false
let lastPageKey = ''
let lastPageAt = 0

function currentPath(): string {
  return (window.location.pathname || '/').slice(0, 512)
}

function enqueue(event: AuditEvent) {
  if (queue.length >= MAX_QUEUE) queue.shift()
  queue.push(event)
  if (queue.length >= MAX_BATCH) {
    void flushAuditEvents()
    return
  }
  if (flushTimer === null) {
    flushTimer = setTimeout(() => {
      void flushAuditEvents()
    }, FLUSH_INTERVAL_MS)
  }
}

// flushAuditEvents sends the queued events as one request and resolves when
// delivery finishes or the short timeout expires. Page unload prefers
// sendBeacon; callers that are about to change or revoke the session (login,
// logout) await the fetch path so events keep the identity they happened
// under. Failures are ignored: auditing must never affect the UI or auth flow.
export function flushAuditEvents(options: FlushOptions = {}): Promise<void> {
  if (flushTimer !== null) {
    clearTimeout(flushTimer)
    flushTimer = null
  }
  if (queue.length === 0) return Promise.resolve()
  const events = queue
  queue = []
  const url = `${apiBase}/audit/events`
  const payload = JSON.stringify({ events })
  if (options.preferBeacon) {
    try {
      if (typeof navigator !== 'undefined' && typeof navigator.sendBeacon === 'function') {
        const blob = new Blob([payload], { type: 'application/json' })
        if (navigator.sendBeacon(url, blob)) return Promise.resolve()
      }
    } catch {
      // fall through to fetch
    }
  }
  return new Promise((resolve) => {
    let settled = false
    let timeout: ReturnType<typeof setTimeout> | null = null
    const finish = () => {
      if (settled) return
      settled = true
      if (timeout !== null) clearTimeout(timeout)
      resolve()
    }
    try {
      const controller = new AbortController()
      timeout = setTimeout(() => {
        controller.abort()
        finish()
      }, FLUSH_TIMEOUT_MS)
      void fetch(url, {
        method: 'POST',
        credentials: 'include',
        keepalive: true,
        headers: { 'Content-Type': 'application/json' },
        body: payload,
        signal: controller.signal,
      })
        .catch(() => {})
        .finally(finish)
    } catch {
      finish()
    }
  })
}

function describeClick(target: EventTarget | null): string | null {
  if (!(target instanceof Element)) return null
  const el = target.closest(
    'a,button,[role="button"],input[type="submit"],input[type="button"],select,summary,label,[data-audit-target]'
  )
  if (!el) return null
  const rawLabel = (
    el.getAttribute('data-audit-target') ||
    el.getAttribute('aria-label') ||
    el.getAttribute('title') ||
    el.textContent ||
    ''
  )
    .replace(/\s+/g, ' ')
    .trim()
  // A label can itself be a URL (for example a repository link's text); strip
  // query and fragment so tokens never reach the audit log.
  const label = rawLabel.replace(/https?:\/\/[^\s]+/g, (url) => url.split(/[?#]/)[0])
  const href = el instanceof HTMLAnchorElement ? el.getAttribute('href') : null
  const cleanHref = href ? href.split(/[?#]/)[0] : null
  const base = label || el.id || el.tagName.toLowerCase()
  return (cleanHref ? `${base} -> ${cleanHref}` : base).slice(0, 255)
}

function handleClick(event: MouseEvent) {
  const target = describeClick(event.target)
  if (!target) return
  enqueue({ kind: 'click', path: currentPath(), target })
}

export function initAuditTracking() {
  if (trackingStarted || typeof window === 'undefined') return
  trackingStarted = true
  document.addEventListener('click', handleClick, true)
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') void flushAuditEvents({ preferBeacon: true })
  })
  window.addEventListener('pagehide', () => {
    void flushAuditEvents({ preferBeacon: true })
  })
}

// recordPageView logs one page_view for the current SPA location. A duplicate
// within a second is dropped so React StrictMode's double effect in
// development does not record the same view twice.
export function recordPageView(path?: string) {
  const normalized = (path || currentPath()).slice(0, 512)
  if (!normalized) return
  const now = Date.now()
  if (normalized === lastPageKey && now - lastPageAt < 1000) return
  lastPageKey = normalized
  lastPageAt = now
  enqueue({ kind: 'page_view', path: normalized })
}
