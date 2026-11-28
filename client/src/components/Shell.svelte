<script lang="ts">
  import type { Snippet } from 'svelte';
  import { copy } from '../lib/i18n';
  import SideNav from './SideNav.svelte';
  import TopBar from './TopBar.svelte';

  let { children }: { children: Snippet } = $props();
</script>

<div class="min-h-dvh bg-bg text-text">
  <TopBar />
  <div class="mx-auto flex w-full max-w-[1600px] flex-col gap-4 px-3 py-4 lg:flex-row lg:px-6">
    <SideNav />
    <main class="min-w-0 flex-1 pb-10">
      {@render children()}
    </main>
  </div>
  <footer class="border-t border-border px-3 py-4 text-center text-xs text-muted lg:px-6">
    <p>
      {copy.footer.note} ·
      <a
        class="text-accent underline underline-offset-2 hover:opacity-80"
        href="https://gitlab.com/niktar411/routeproof"
        target="_blank"
        rel="noopener noreferrer">{copy.footer.source}</a
      >
      ·
      <a
        class="text-accent underline underline-offset-2 hover:opacity-80"
        href="https://gitlab.com/niktar411/routeproof/-/blob/main/docs/plan.md"
        target="_blank"
        rel="noopener noreferrer">{copy.footer.project}</a
      >
    </p>
  </footer>
</div>
