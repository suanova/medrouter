import { withBasePath } from '@/lib/base-path'
import { cn } from '@/lib/utils'

interface BrandLogoProps {
  className?: string
  showWordmark?: boolean
}

// MedRouter mark: the SUANOVA spiral.
export function BrandLogo({ className, showWordmark = true }: BrandLogoProps) {
  return (
    <span className={cn('inline-flex items-center gap-2 font-semibold tracking-tight', className)}>
      <img
        src={withBasePath('/favicon.png')}
        alt='MedRouter'
        className='h-[1.5em] w-[1.5em] shrink-0 object-contain'
      />
      {showWordmark && <span className='leading-none'>MedRouter</span>}
    </span>
  )
}
