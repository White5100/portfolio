<script lang="ts">
  import { onMount } from 'svelte';
  import { copy } from '../lib/i18n';

  const STORAGE_KEY = 'rp-cookie-consent';

  let visible = $state(false);
  let details = $state(false);

  onMount(() => {
    try {
      visible = !localStorage.getItem(STORAGE_KEY);
    } catch {
      visible = true;
    }
    const open = (): void => {
      details = true;
      visible = true;
    };
    window.addEventListener('rp:cookie-settings', open);
    return () => window.removeEventListener('rp:cookie-settings', open);
  });

  function choose(value: 'all' | 'necessary'): void {
    try {
      localStorage.setItem(STORAGE_KEY, value);
      document.cookie = `rp_consent=${value}; Max-Age=31536000; Path=/; SameSite=Lax`;
    } catch {
      // Storage may be blocked; the banner should still close.
    }
    visible = false;
  }
</script>

{#if visible}
  <div class="fixed bottom-3 left-1/2 z-50 w-[calc(100%-1.5rem)] max-w-lg -translate-x-1/2">
    <div
      role="dialog"
      aria-labelledby="cookie-title"
      aria-describedby="cookie-text"
      class="relative rounded-xl border border-border bg-surface p-4 shadow-lg sm:p-5"
    >
      <button
        type="button"
        class="absolute top-2 right-2 grid h-7 w-7 place-items-center rounded-md text-lg leading-none text-muted hover:bg-surface-2 hover:text-text"
        aria-label={copy.common.close}
        onclick={() => choose('necessary')}
      >
        ×
      </button>
      <div class="flex items-start gap-3 pr-6">
        <span class="mt-0.5 grid h-8 w-8 shrink-0 place-items-center rounded-lg bg-accent-soft text-accent">
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M12 3a9 9 0 1 0 9 9 4 4 0 0 1-5-5 4 4 0 0 1-4-4Z" />
            <circle cx="9" cy="10" r="1" fill="currentColor" stroke="none" />
            <circle cx="14" cy="15" r="1" fill="currentColor" stroke="none" />
          </svg>
        </span>
        <div class="min-w-0">
          <h2 id="cookie-title" class="text-sm font-semibold text-text">{copy.cookie.title}</h2>
          <p id="cookie-text" class="mt-1 text-xs leading-relaxed text-muted">{copy.cookie.text}</p>
          <p class="mt-2 text-xs leading-relaxed text-muted">{copy.cookie.law}</p>
          {#if details}
            <p class="mt-2 text-xs leading-relaxed text-muted">{copy.cookie.details}</p>
            <p class="mt-2 text-xs leading-relaxed text-muted">{copy.cookie.rights}</p>
          {/if}
          <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1">
            <button
              type="button"
              class="text-xs font-medium text-accent underline underline-offset-2"
              aria-expanded={details}
              onclick={() => {
                details = !details;
              }}
            >
              {copy.cookie.more}
            </button>
            <a class="text-xs font-medium text-accent underline underline-offset-2" href="#/privacy">
              {copy.cookie.policy}
            </a>
          </div>
        </div>
      </div>
      <div class="mt-4 flex flex-row justify-end gap-2">
        <button
          type="button"
          class="flex-1 rounded-lg border border-border bg-surface px-3 py-2 text-xs text-text transition hover:bg-surface-2 sm:flex-none sm:px-4 sm:text-sm"
          onclick={() => choose('necessary')}
        >
          {copy.cookie.necessary}
        </button>
        <button
          type="button"
          class="flex-1 rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white transition hover:bg-accent/90 sm:flex-none sm:px-5"
          onclick={() => choose('all')}
        >
          {copy.cookie.accept}
        </button>
      </div>
    </div>
  </div>
{/if}
