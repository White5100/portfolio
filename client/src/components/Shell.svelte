<script lang="ts">
  import type { Snippet } from 'svelte';
  import { copy } from '../lib/i18n';
  import CookieConsent from './CookieConsent.svelte';
  import SideNav from './SideNav.svelte';
  import TopBar from './TopBar.svelte';

  let { children }: { children: Snippet } = $props();

  function openCookieSettings(): void {
    window.dispatchEvent(new Event('rp:cookie-settings'));
  }
</script>

<div class="min-h-dvh bg-bg text-text">
  <a
    href="#content"
    class="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-lg focus:bg-surface focus:px-3 focus:py-2 focus:text-sm focus:text-accent focus:shadow"
  >
    {copy.common.skipToContent}
  </a>
  <TopBar />
  <div class="mx-auto flex w-full max-w-[1600px] flex-col gap-4 px-3 py-4 lg:flex-row lg:px-6">
    <SideNav />
    <main id="content" class="min-w-0 flex-1 pb-10">
      {@render children()}
    </main>
  </div>
  <footer class="border-t border-border bg-surface">
    <div
      class="mx-auto flex w-full max-w-[1600px] flex-col gap-2 px-3 py-4 text-xs text-muted sm:flex-row sm:items-center sm:justify-between lg:px-6"
    >
      <p>{copy.footer.note}</p>
      <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
        <a
          class="underline underline-offset-2 hover:text-accent"
          href="https://gitlab.com/niktar411/routeproof/-/blob/main/docs/plan.md"
          target="_blank"
          rel="noopener noreferrer">{copy.footer.project}</a
        >
        <a
          class="underline underline-offset-2 hover:text-accent"
          href="https://gitlab.com/niktar411/routeproof"
          target="_blank"
          rel="noopener noreferrer">{copy.footer.source}</a
        >
        <button
          type="button"
          class="underline underline-offset-2 hover:text-accent"
          onclick={openCookieSettings}>{copy.cookie.settings}</button
        >
      </div>
    </div>
  </footer>
  <CookieConsent />
</div>
