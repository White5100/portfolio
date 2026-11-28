<script lang="ts">
  import { onMount } from 'svelte';
  import NetworkMap from '../components/NetworkMap.svelte';
  import { copy } from '../lib/i18n';

  type RealRoute = {
    number: string;
    name: string;
    from: string;
    to: string;
    geometry: [number, number][];
    stops: { name: string; lon: number; lat: number }[];
  };

  let routes = $state<RealRoute[]>([]);
  let selected = $state('');
  let query = $state('');
  let error = $state('');

  onMount(async () => {
    try {
      const response = await fetch('/data/real-routes.json');
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = (await response.json()) as { routes: RealRoute[] };
      routes = data.routes;
    } catch (caught) {
      error = caught instanceof Error ? caught.message : copy.common.error;
    }
  });

  const filtered = $derived(
    routes.filter((route) => {
      const q = query.trim().toLowerCase();
      return q === '' || route.number.toLowerCase().includes(q) || route.name.toLowerCase().includes(q);
    }),
  );
</script>

<section class="space-y-4">
  <header>
    <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.network.title}</h1>
    <p class="mt-1 text-sm text-muted">{copy.network.subtitle}</p>
  </header>

  <div class="rounded-xl border border-border bg-surface p-3">
    <div class="flex flex-wrap items-center gap-2">
      <label class="min-w-0 flex-1">
        <span class="sr-only">{copy.network.search}</span>
        <input
          class="w-full rounded-lg border border-border bg-surface-2 px-3 py-2 text-sm text-text outline-none focus:border-accent"
          type="search"
          placeholder={copy.network.placeholder}
          bind:value={query}
        />
      </label>
      <span class="text-xs text-muted tabular-nums">{filtered.length} / {routes.length}</span>
      {#if selected}
        <button
          type="button"
          class="rounded-md border border-border bg-surface-2 px-2 py-1 text-xs text-text hover:bg-surface"
          onclick={() => (selected = '')}
        >
          {copy.network.reset}
        </button>
      {/if}
    </div>
  </div>

  {#if error}
    <div class="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-xs text-danger">
      {copy.common.apiUnavailable}: {error}
    </div>
  {/if}

  {#if routes.length > 0}
    <NetworkMap {routes} {selected} onselect={(value) => (selected = value)} />
  {/if}

  <div class="rounded-xl border border-border bg-surface">
    <div class="flex items-center justify-between border-b border-border px-4 py-3">
      <h2 class="text-sm font-semibold">{copy.network.list}</h2>
      <span class="text-[11px] text-muted">{copy.network.source}</span>
    </div>
    <div class="scrollbar-thin max-h-[520px] overflow-y-auto p-2">
      <div class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
        {#each filtered as route (route.number)}
          <button
            type="button"
            aria-pressed={selected === route.number}
            class={`rounded-lg border p-3 text-left transition ${
              selected === route.number
                ? 'border-accent/50 bg-accent-soft'
                : 'border-border bg-surface hover:bg-surface-2'
            }`}
            onclick={() => (selected = selected === route.number ? '' : route.number)}
          >
            <div class="flex items-baseline justify-between gap-2">
              <span class="text-sm font-semibold text-text">№{route.number}</span>
              <span class="text-[11px] text-muted tabular-nums">{route.stops.length} ост.</span>
            </div>
            <div class="mt-1 truncate text-xs text-muted">{route.from} → {route.to}</div>
          </button>
        {/each}
      </div>
      {#if filtered.length === 0}
        <p class="p-4 text-center text-xs text-muted">{copy.filters.empty}</p>
      {/if}
    </div>
  </div>

  <p class="text-[11px] leading-relaxed text-muted">
    {copy.network.note}
  </p>
</section>
