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

<nav class="hidden w-52 shrink-0 lg:block" aria-label={copy.nav.main}>
  <div class="sticky top-4 space-y-1">
    {#each items as item}
      <a
        href={`#${item.path}`}
        class={`flex items-center gap-2 rounded-lg px-3 py-2 text-sm transition ${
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
