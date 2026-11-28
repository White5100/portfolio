<script lang="ts">
  import Shell from './components/Shell.svelte';
  import { router, tripIDFromPath } from './lib/router.svelte';
  import LiveMap from './routes/LiveMap.svelte';
  import Quality from './routes/Quality.svelte';
  import Reports from './routes/Reports.svelte';
  import Scenario from './routes/Scenario.svelte';
  import Trip from './routes/Trip.svelte';
</script>

<Shell>
  {#if router.path === '/'}
    <LiveMap />
  {:else if router.path.startsWith('/scenario')}
    <Scenario />
  {:else if router.path.startsWith('/trip')}
    {#key router.path}
      <Trip tripID={tripIDFromPath(router.path)} />
    {/key}
  {:else if router.path.startsWith('/quality')}
    <Quality />
  {:else if router.path.startsWith('/reports')}
    <Reports />
  {:else}
    <div class="rounded-lg border border-border bg-surface p-8 text-center">
      <p class="text-sm text-text">Страница не найдена</p>
      <a class="mt-2 inline-block text-xs text-accent hover:underline" href="#/">
        На Live-карту
      </a>
    </div>
  {/if}
</Shell>
