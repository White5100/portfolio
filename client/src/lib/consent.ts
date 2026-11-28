export const CONSENT_STORAGE_KEY = 'rp-cookie-consent';
export const CONSENT_COOKIE = 'rp_consent';

export type ConsentValue = 'all' | 'necessary';

export function readConsent(): ConsentValue | null {
  try {
    const value = localStorage.getItem(CONSENT_STORAGE_KEY);
    if (value === 'all' || value === 'necessary') {
      return value;
    }
  } catch {
    // Storage can be blocked by the browser; treat it as no choice yet.
  }
  return null;
}

export function saveConsent(value: ConsentValue): void {
  try {
    localStorage.setItem(CONSENT_STORAGE_KEY, value);
    // biome-ignore lint/suspicious/noDocumentCookie: one tiny same-site consent preference
    document.cookie = `${CONSENT_COOKIE}=${value}; Max-Age=31536000; Path=/; SameSite=Lax`;
  } catch {
    // The banner still closes even when storage is unavailable.
  }
}

export function clearConsent(): void {
  try {
    localStorage.removeItem(CONSENT_STORAGE_KEY);
    // biome-ignore lint/suspicious/noDocumentCookie: clear the same consent preference
    document.cookie = `${CONSENT_COOKIE}=; Max-Age=0; Path=/; SameSite=Lax`;
  } catch {
    // Nothing to clear when storage is blocked.
  }
}
