import { useEffect, useState } from 'react';

export function useDebouncedValue(value: string) {
  const [debounced, setDebounced] = useState(value);

  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), value.length < 2 ? 0 : 220);
    return () => window.clearTimeout(timer);
  }, [value]);

  return debounced;
}
