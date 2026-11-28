function normalize(hash: string): string {
  const value = hash.replace(/^#/, '');
  return value.startsWith('/') ? value : `/${value}`;
}

const PREVIOUS_KEY = 'rp-previous-path';

export const router = $state({
  path: typeof location === 'undefined' ? '/' : normalize(location.hash),
});

if (typeof window !== 'undefined') {
  window.addEventListener('hashchange', () => {
    const previous = router.path;
    router.path = normalize(location.hash);
    if (previous !== router.path) {
      try {
        sessionStorage.setItem(PREVIOUS_KEY, previous);
      } catch {
        // Private mode can block sessionStorage; the referrer fallback still works.
      }
    }
  });
}

export function navigate(path: string): void {
  if (typeof window === 'undefined') {
    return;
  }
  location.hash = path;
}

// Return to the previous in-app screen. A deep link opened in a fresh tab has
// no in-app history, so it falls back to the map instead of leaving the site.
export function goBack(): void {
  if (typeof window === 'undefined') {
    return;
  }
  let previous = '';
  try {
    previous = sessionStorage.getItem(PREVIOUS_KEY) ?? '';
  } catch {
    previous = '';
  }
  if (previous !== '' && previous !== router.path) {
    navigate(previous);
    return;
  }
  if (window.history.length > 1 && document.referrer.startsWith(location.origin)) {
    window.history.back();
    return;
  }
  navigate('/');
}

export function tripIDFromPath(path: string): string {
  const parts = path.split('/').filter(Boolean);
  return parts[0] === 'trip' ? (parts[1] ?? '') : '';
}
