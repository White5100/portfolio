<script lang="ts">
  import { copy } from '../lib/i18n';
  import { router } from '../lib/router.svelte';

  const items = [
    { path: '/', label: copy.nav.live, icon: '◉' },
    { path: '/scenario', label: copy.nav.scenario, icon: '＋' },
    { path: '/quality', label: copy.nav.quality, icon: '✓' },
    { path: '/reports', label: copy.nav.reports, icon: '▤' },
  ];

  function isActive(path: string): boolean {
    return path === '/' ? router.path === '/' : router.path.startsWith(path);
  }
</script>

<nav
  class="-mx-3 overflow-x-auto px-3 pb-1 lg:mx-0 lg:w-52 lg:shrink-0 lg:overflow-visible lg:px-0 lg:pb-0"
  aria-label={copy.nav.main}
>
  <div class="flex gap-1 lg:sticky lg:top-4 lg:block lg:space-y-1">
    {#each items as item}
      <a
        href={`#${item.path}`}
        class={`flex shrink-0 items-center gap-2 whitespace-nowrap rounded-lg px-3 py-2 text-sm transition ${
          isActive(item.path)
            ? 'bg-accent/15 text-accent'
            : 'text-muted hover:bg-surface-2 hover:text-text'
        }`}
      >
        <span class="w-4 text-center text-xs">{item.icon}</span>
        <span>{item.label}</span>
      </a>
    {/each}
  </div>
</nav>
