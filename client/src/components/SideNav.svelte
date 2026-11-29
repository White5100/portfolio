<script lang="ts">
  import { copy } from '../lib/i18n';
  import { router } from '../lib/router.svelte';

  const items = [
    { path: '/', label: copy.nav.live, icon: 'M4 17l5-12 6 14 5-12' },
    { path: '/scenario', label: copy.nav.scenario, icon: 'M12 5v14M5 12h14' },
    { path: '/quality', label: copy.nav.quality, icon: 'M20 6L9 17l-5-5' },
    { path: '/reports', label: copy.nav.reports, icon: 'M7 3h7l4 4v14H7zM14 3v5h5' },
    { path: '/api-access', label: copy.nav.api, icon: 'M8 9l-3 3 3 3M16 9l3 3-3 3' },
  ];

  function isActive(path: string): boolean {
    return path === '/' ? router.path === '/' : router.path.startsWith(path);
  }
</script>

<nav
  class="w-full overflow-x-auto lg:w-56 lg:shrink-0 lg:overflow-visible"
  aria-label={copy.nav.main}
>
  <div
    class="grid grid-cols-2 gap-1 sm:grid-cols-4 lg:sticky lg:top-20 lg:block lg:space-y-1 lg:rounded-xl lg:border lg:border-border lg:bg-surface lg:p-2"
  >
    <div class="hidden px-3 pt-2 pb-1 text-[11px] font-medium tracking-wide text-muted uppercase lg:block">
      {copy.nav.sections}
    </div>
    {#each items as item}
      <a
        href={`#${item.path}`}
        aria-current={isActive(item.path) ? 'page' : undefined}
        class={`flex shrink-0 items-center gap-2 rounded-lg px-2 py-1.5 text-xs whitespace-nowrap transition lg:gap-2.5 lg:px-3 lg:py-2 lg:text-sm ${
          isActive(item.path)
            ? 'bg-accent-soft font-medium text-accent'
            : 'text-muted hover:bg-surface-2 hover:text-text'
        }`}
      >
        <svg
          viewBox="0 0 24 24"
          class="h-4 w-4 shrink-0"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d={item.icon} />
        </svg>
        <span>{item.label}</span>
      </a>
    {/each}
  </div>
</nav>
