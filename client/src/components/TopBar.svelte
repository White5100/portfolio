<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import { copy } from '../lib/i18n';
  import type { Health } from '../lib/types';

  let health = $state<Health | null>(null);
  let mode = $state<'loading' | 'live' | 'demo'>('loading');

  onMount(() => {
    // Health is useful but not needed for the first paint: run it after the
    // initial render so it does not sit on the LCP critical path.
    const timer = setTimeout(() => {
      void loadHealth();
    }, 0);
    return () => clearTimeout(timer);
  });

  async function loadHealth(): Promise<void> {
    try {
      const result = await api.health();
      health = result;
      mode = result.status === 'ok' ? 'live' : 'demo';
    } catch {
      mode = 'demo';
    }
  }

  const modeLabel = $derived(
    mode === 'live' ? copy.common.apiOk : mode === 'loading' ? '…' : copy.common.demoMode,
  );
  const modeClass = $derived(
    mode === 'live'
      ? 'border-success/30 bg-success/10 text-success'
      : 'border-warning/30 bg-warning/10 text-warning',
  );
</script>

<header class="sticky top-0 z-40 border-b border-border bg-surface/95 backdrop-blur">
  <div class="mx-auto flex w-full max-w-[1600px] items-center justify-between gap-4 px-3 py-2.5 lg:px-6">
    <a href="#/" class="flex min-w-0 items-center gap-3">
      <span class="grid h-9 w-9 shrink-0 place-items-center rounded-lg bg-accent text-white">
        <svg viewBox="0 0 24 24" class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M4 18c4.5 0 4-12 8-12s3.5 12 8 12" stroke-linecap="round" />
          <circle cx="4" cy="18" r="2" fill="currentColor" stroke="none" />
          <circle cx="20" cy="18" r="2" fill="currentColor" stroke="none" />
        </svg>
      </span>
      <span class="min-w-0">
        <span class="block truncate text-[15px] leading-tight font-semibold tracking-tight">
          {copy.appName}
        </span>
        <span class="hidden truncate text-[11px] text-muted sm:block">{copy.tagline}</span>
      </span>
    </a>

    <div class="flex shrink-0 items-center gap-2">
      {#if health?.commit}
        <span
          class="hidden rounded-md border border-border bg-surface-2 px-2 py-1 font-mono text-[11px] text-muted md:inline"
        >
          {health.commit}
        </span>
      {/if}
      <span class={`inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-[11px] ${modeClass}`}>
        <span class="h-1.5 w-1.5 rounded-full bg-current"></span>
        {modeLabel}
      </span>
    </div>
  </div>
</header>
