function normalize(hash: string): string {
  const value = hash.replace(/^#/, '');
  return value.startsWith('/') ? value : `/${value}`;
}

export const router = $state({
  path: typeof location === 'undefined' ? '/' : normalize(location.hash),
});

if (typeof window !== 'undefined') {
  window.addEventListener('hashchange', () => {
    router.path = normalize(location.hash);
  });
}

export function navigate(path: string): void {
  if (typeof window === 'undefined') {
    return;
  }
  location.hash = path;
}

export function tripIDFromPath(path: string): string {
  const parts = path.split('/').filter(Boolean);
  return parts[0] === 'trip' ? (parts[1] ?? '') : '';
}
