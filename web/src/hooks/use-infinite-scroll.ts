import { useEffect, useRef } from 'react'

interface InfiniteScrollOptions {
  hasNextPage: boolean
  isFetchingNextPage: boolean
  fetchNextPage: () => unknown
  // Pause automatic loading (for example after a failed next-page request so
  // the user explicitly retries instead of looping on errors).
  disabled?: boolean
  rootMargin?: string
}

// useInfiniteScroll observes a sentinel near the end of a list and fetches the
// next page before it becomes visible. A manual "load more" button still works
// as a fallback; the observer simply calls the same fetchNextPage.
export function useInfiniteScroll<T extends Element>({
  hasNextPage,
  isFetchingNextPage,
  fetchNextPage,
  disabled = false,
  rootMargin = '400px',
}: InfiniteScrollOptions) {
  const sentinelRef = useRef<T | null>(null)
  const fetchNextPageRef = useRef(fetchNextPage)
  fetchNextPageRef.current = fetchNextPage

  const active = hasNextPage && !isFetchingNextPage && !disabled

  useEffect(() => {
    const node = sentinelRef.current
    if (!active || !node || typeof IntersectionObserver === 'undefined') return
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          void fetchNextPageRef.current()
        }
      },
      { rootMargin }
    )
    observer.observe(node)
    return () => observer.disconnect()
  }, [active, rootMargin])

  return sentinelRef
}
