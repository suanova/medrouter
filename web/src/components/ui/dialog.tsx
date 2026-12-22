import { X } from 'lucide-react'
import { useEffect, useId, type ReactNode } from 'react'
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

  useEffect(() => {
    if (!open) return
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKeyDown)
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.body.style.overflow = previousOverflow
    }
  }, [open, onClose])

  if (!open) return null

  return createPortal(
    <div
      className='fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/50 p-4 backdrop-blur-[1px] sm:items-center sm:p-6'
      role='presentation'
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div
        role='dialog'
        aria-modal='true'
        aria-labelledby={titleId}
        className={cn(
          'relative my-auto flex max-h-[calc(100svh-2rem)] w-full max-w-3xl flex-col overflow-hidden rounded-2xl border bg-background text-foreground shadow-2xl sm:max-h-[calc(100svh-3rem)]',
          className
        )}
      >
        <div className='flex shrink-0 items-start justify-between gap-4 border-b px-6 py-4'>
          <div>
            <h2 id={titleId} className='text-lg font-semibold'>
              {title}
            </h2>
            {description ? (
              <p className='mt-1 text-sm text-muted-foreground'>{description}</p>
            ) : null}
          </div>
          <button
            type='button'
            onClick={onClose}
            aria-label={closeLabel}
            title={closeLabel}
            className='rounded-md p-1 text-muted-foreground transition hover:bg-muted hover:text-foreground'
          >
            <X aria-hidden='true' className='h-5 w-5' />
          </button>
        </div>
        <div className='min-h-0 flex-1 overflow-y-auto px-6 py-5'>{children}</div>
      </div>
    </div>,
    document.body
  )
}
