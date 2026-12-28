import { X } from 'lucide-react'
import { useEffect, useId, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

import { cn } from '@/lib/utils'

interface DialogProps {
  open: boolean
  onClose: () => void
  title: string
  description?: string
  closeLabel: string
  children: ReactNode
  className?: string
}

export function Dialog({
  open,
  onClose,
  title,
  description,
  closeLabel,
  children,
  className,
}: DialogProps) {
  const titleId = useId()
  const dialogRef = useRef<HTMLDivElement>(null)
  const onCloseRef = useRef(onClose)
  onCloseRef.current = onClose

  useEffect(() => {
    if (!open) return
    const previousFocus =
      document.activeElement instanceof HTMLElement ? document.activeElement : null
    const node = dialogRef.current
    const focusable = () =>
      Array.from(
        node?.querySelectorAll<HTMLElement>(
          'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])'
        ) ?? []
      ).filter((element) => element.getClientRects().length > 0)
    const frame = requestAnimationFrame(() => {
      const items = focusable()
      ;(items[0] ?? node)?.focus()
    })
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onCloseRef.current()
        return
      }
      if (event.key !== 'Tab') return
      const items = focusable()
      if (items.length === 0) {
        event.preventDefault()
        node?.focus()
        return
      }
      const first = items[0]
      const last = items[items.length - 1]
      const active = document.activeElement
      if (event.shiftKey && (active === first || active === node)) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && active === last) {
        event.preventDefault()
        first.focus()
      }
    }
    document.addEventListener('keydown', onKeyDown)
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      cancelAnimationFrame(frame)
      document.removeEventListener('keydown', onKeyDown)
      document.body.style.overflow = previousOverflow
      previousFocus?.focus()
    }
  }, [open])

  if (!open) return null

  return createPortal(
    <div
      className='fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-secondary/85 p-4 backdrop-blur-[2px] sm:items-center sm:p-6'
      role='presentation'
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div
        ref={dialogRef}
        role='dialog'
        tabIndex={-1}
        aria-modal='true'
        aria-labelledby={titleId}
        className={cn(
          'relative my-auto flex max-h-[calc(100svh-2rem)] w-full max-w-[720px] flex-col overflow-hidden rounded-[14px] border bg-card text-card-foreground shadow-xl sm:max-h-[calc(100svh-3rem)]',
          className
        )}
      >
        <div className='flex shrink-0 items-start justify-between gap-4 border-b px-6 pb-4 pt-5'>
          <div>
            <h2 id={titleId} className='text-[26px] font-bold leading-tight tracking-tight'>
              {title}
            </h2>
            {description ? (
              <p className='mt-2 text-[13px] text-muted-foreground'>{description}</p>
            ) : null}
          </div>
          <button
            type='button'
            onClick={onClose}
            aria-label={closeLabel}
            title={closeLabel}
            className='grid h-9 w-9 shrink-0 place-items-center rounded-lg border bg-card text-muted-foreground transition hover:bg-muted hover:text-foreground'
          >
            <X aria-hidden='true' className='h-4 w-4' />
          </button>
        </div>
        <div className='min-h-0 flex-1 overflow-y-auto px-6 py-5'>{children}</div>
      </div>
    </div>,
    document.body
  )
}
