import { createElement, lazy, useEffect, useState, type ComponentType } from 'react';

let anyPageShown = false;

/**
 * React.lazy for a routed page, without its delay on the first page of a visit.
 * React keeps a Suspense fallback up for at least 300ms, and a page sends its
 * API calls only once it mounts, so the first page swaps in through state
 * instead. Later pages do suspend: the router navigates in a transition, which
 * keeps the previous page on screen until the next one has loaded.
 */
export function lazyPage<P extends object>(load: () => Promise<ComponentType<P>>, Fallback: ComponentType) {
  let loaded: ComponentType<P> | null = null;
  const preload = async () => {
    const page = await load();
    loaded = page;
    return { default: page };
  };
  const Lazy = lazy(preload) as unknown as ComponentType<P>;

  function LazyPage(props: P) {
    const [Page, setPage] = useState<ComponentType<P> | null>(() => loaded ?? (anyPageShown ? Lazy : null));

    useEffect(() => {
      if (Page) {
        anyPageShown = true;
        return;
      }
      let mounted = true;
      preload().then(
        (module) => {
          if (mounted) setPage(() => module.default);
        },
        (error: unknown) => {
          // Thrown while rendering, so the error boundary shows it.
          if (mounted) {
            setPage(() => {
              throw error;
            });
          }
        },
      );
      return () => {
        mounted = false;
      };
    }, [Page]);

    return Page ? createElement(Page, props) : createElement(Fallback);
  }

  return Object.assign(LazyPage, { preload });
}
