<script lang="ts">
  import { onMount } from 'svelte';
  import { readConsent, saveConsent, type ConsentValue } from '../lib/consent';
  import { copy } from '../lib/i18n';

  let visible = $state(false);

  onMount(() => {
    visible = readConsent() === null;
  });

  function choose(value: ConsentValue): void {
    saveConsent(value);
    visible = false;
  }
</script>

{#if visible}
  <div class="fixed bottom-3 left-1/2 z-50 w-[calc(100%-1.5rem)] max-w-md -translate-x-1/2">
    <div
      role="dialog"
      aria-labelledby="cookie-title"
      aria-describedby="cookie-text"
      class="relative rounded-xl border border-border bg-surface p-3 shadow-lg sm:p-4"
    >
      <button
        type="button"
        class="absolute top-2 right-2 grid h-8 w-8 place-items-center rounded-md text-lg leading-none text-muted hover:bg-surface-2 hover:text-text"
        aria-label={copy.common.close}
        onclick={() => {
          visible = false;
        }}
      >
        ×
      </button>
      <div class="flex items-start gap-2 pr-8 sm:gap-3">
        <span class="mt-0.5 grid h-8 w-8 shrink-0 place-items-center rounded-lg bg-accent-soft text-accent">
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M12 3a9 9 0 1 0 9 9 4 4 0 0 1-5-5 4 4 0 0 1-4-4Z" />
            <circle cx="9" cy="10" r="1" fill="currentColor" stroke="none" />
            <circle cx="14" cy="15" r="1" fill="currentColor" stroke="none" />
          </svg>
        </span>
        <div class="min-w-0">
          <h2 id="cookie-title" class="text-sm font-semibold text-text">{copy.cookie.title}</h2>
          <p id="cookie-text" class="mt-1 text-xs leading-relaxed text-muted">
            {copy.cookie.text}
            <a
              class="font-medium text-accent underline underline-offset-2"
              href="#/cookies"
              onclick={() => {
                visible = false;
              }}>{copy.cookie.more}</a
            >.
          </p>
        </div>
      </div>
      <button
        type="button"
        class="mt-3 w-full rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white transition hover:bg-accent/90"
        onclick={() => choose('all')}
      >
        {copy.cookie.accept}
      </button>
    </div>
  </div>
{/if}
