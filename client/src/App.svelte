<script lang="ts">
  import Shell from './components/Shell.svelte';
  import { copy } from './lib/i18n';
  import { router, tripIDFromPath } from './lib/router.svelte';
  import LiveMap from './routes/LiveMap.svelte';
  import About from './routes/About.svelte';
  import ApiAccess from './routes/ApiAccess.svelte';
  import Cookies from './routes/Cookies.svelte';
  import Privacy from './routes/Privacy.svelte';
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
  {:else if router.path.startsWith('/api-access')}
    <ApiAccess />
  {:else if router.path.startsWith('/about')}
    <About />
  {:else if router.path.startsWith('/cookies')}
    <Cookies />
  {:else if router.path.startsWith('/privacy')}
    <Privacy />
  {:else}
    <div class="rounded-lg border border-border bg-surface p-8 text-center">
      <p class="text-sm text-text">{copy.common.notFound}</p>
      <a class="mt-2 inline-block text-xs text-accent hover:underline" href="#/">
        {copy.common.backToMap}
      </a>
    </div>
  {/if}
</Shell>
