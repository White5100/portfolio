<script lang="ts">
  import { onMount } from 'svelte';
  import { copy } from '../lib/i18n';
  import { installState } from '../lib/install.svelte';

  let open = $state(false);

  onMount(() => {
    installState.init();
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        open = false;
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  async function start(): Promise<void> {
    installState.init();
    let outcome: 'accepted' | 'dismissed' | 'unavailable' = 'unavailable';
    try {
      outcome = await installState.prompt();
    } catch {
      outcome = 'unavailable';
    }
    // Яндекс на Android часто не даёт beforeinstallprompt. Тогда показываем
    // инструкцию, а не прячем кнопку и не оставляем пользователя без действия.
    if (outcome !== 'accepted') {
      open = true;
    }
  }
</script>

{#if !installState.standalone}
  <button
    type="button"
    class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-accent/40 bg-accent-soft px-2.5 text-xs font-medium text-accent transition hover:bg-accent/15"
    aria-label={copy.install.download}
    title={copy.install.download}
    onclick={start}
  >
    <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2">
      <path d="M12 3v12m0 0 4-4m-4 4-4-4" stroke-linecap="round" stroke-linejoin="round" />
      <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" stroke-linecap="round" />
    </svg>
    <span class="hidden md:inline">{copy.install.download}</span>
  </button>
{/if}

{#if open}
  <div
    class="fixed inset-0 z-50 grid place-items-center bg-black/45 px-4 py-6"
    role="presentation"
    onclick={(event) => {
      if (event.target === event.currentTarget) {
        open = false;
      }
    }}
  >
    <div
      class="w-full max-w-md rounded-2xl border border-border bg-surface p-5 shadow-xl"
      role="dialog"
      aria-modal="true"
      aria-labelledby="install-title"
    >
      <div class="flex items-start justify-between gap-3">
        <h2 id="install-title" class="text-base font-semibold">{copy.install.title}</h2>
        <button
          type="button"
          class="rounded-md px-2 py-1 text-sm text-muted transition hover:bg-surface-2 hover:text-text"
          aria-label={copy.install.close}
          onclick={() => {
            open = false;
          }}
        >
          ✕
        </button>
      </div>
      <p class="mt-2 text-sm leading-relaxed text-muted">{copy.install.lead}</p>

      <div class="mt-4 hidden justify-center sm:flex">
        <img
          src="/qr-site.svg"
          alt={copy.install.qrAlt}
          class="h-40 w-40 rounded-lg border border-border bg-white p-2"
          width="160"
          height="160"
        />
      </div>

      <div class="mt-4 space-y-2 text-sm">
        <p class="rounded-lg border border-border bg-surface-2 p-3 text-muted">
          <span class="font-medium text-text">Android:</span>
          {copy.install.android}
        </p>
        <p class="rounded-lg border border-border bg-surface-2 p-3 text-muted">
          <span class="font-medium text-text">iPhone:</span>
          {copy.install.ios}
        </p>
        <p class="text-xs text-muted">{copy.install.desktop}</p>
      </div>
    </div>
  </div>
{/if}
