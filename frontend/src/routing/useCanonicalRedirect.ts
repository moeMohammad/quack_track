import { useEffect } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';

export function useCanonicalRedirect(canonicalPath: string | null, keepSearch = true) {
  const { pathname, search, hash } = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    if (!canonicalPath) {
      return;
    }
    const canonical = `${canonicalPath}${keepSearch ? search : ''}${hash}`;
    if (`${pathname}${search}${hash}` !== canonical) {
      navigate(canonical, { replace: true });
    }
  }, [canonicalPath, hash, keepSearch, navigate, pathname, search]);
}
