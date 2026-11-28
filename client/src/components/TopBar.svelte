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
    mode === 'live' ? 'API ok' : mode === 'loading' ? '…' : copy.common.demoMode,
  );
  const modeClass = $derived(
    mode === 'live'
      ? 'border-success/40 bg-success/10 text-success'
      : 'border-warning/40 bg-warning/10 text-warning',
  );
</script>

<header class="border-b border-border bg-surface/80 backdrop-blur">
  <div class="mx-auto flex w-full max-w-[1600px] items-center justify-between gap-4 px-3 py-3 lg:px-6">
    <a href="#/" class="flex min-w-0 items-center gap-3">
      <span
        class="grid h-9 w-9 shrink-0 place-items-center rounded-lg border border-accent/40 bg-accent/15 text-sm font-semibold text-accent"
      >
        RP
      </span>
      <span class="min-w-0">
        <span class="block truncate text-sm font-semibold tracking-tight">{copy.appName}</span>
        <span class="hidden truncate text-xs text-muted sm:block">{copy.tagline}</span>
      </span>
    </a>

    <div class="flex items-center gap-2">
      {#if health?.commit}
        <span class="hidden rounded-md border border-border px-2 py-1 text-[11px] text-muted md:inline">
          {health.commit}
        </span>
      {/if}
      <span class={`rounded-md border px-2 py-1 text-[11px] ${modeClass}`}>
        {modeLabel}
      </span>
    </div>
  </div>
</header>
