<script lang="ts">
  import type { Snippet } from 'svelte';
  import { onDestroy } from 'svelte';
  import { copy } from '../lib/i18n';
  import CookieConsent from './CookieConsent.svelte';
  import SideNav from './SideNav.svelte';
  import TopBar from './TopBar.svelte';

  let { children }: { children: Snippet } = $props();

  const PHONE = '+7 996 329-50-09';
  const PHONE_RAW = '+79963295009';
  const EMAIL = 'niktar411@yandex.ru';

  let copied = $state('');
  let copyTimer: ReturnType<typeof setTimeout> | null = null;

  onDestroy(() => {
    if (copyTimer) {
      clearTimeout(copyTimer);
    }
  });

  // Contacts are copied instead of opening a dialer or mail client.
  async function copyContact(value: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      // The Clipboard API can be blocked outside a secure context.
      const field = document.createElement('textarea');
      field.value = value;
      field.setAttribute('readonly', '');
      field.style.position = 'fixed';
      field.style.opacity = '0';
      document.body.appendChild(field);
      field.select();
      document.execCommand('copy');
      field.remove();
    }
    copied = value;
    if (copyTimer) {
      clearTimeout(copyTimer);
    }
    copyTimer = setTimeout(() => {
      copied = '';
    }, 1800);
  }

  function openCookieSettings(): void {
    window.dispatchEvent(new Event('rp:cookie-settings'));
  }
</script>

<div class="flex min-h-dvh flex-col bg-bg text-text">
  <a
    href="#content"
    class="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-lg focus:bg-surface focus:px-3 focus:py-2 focus:text-sm focus:text-accent focus:shadow"
  >
    {copy.common.skipToContent}
  </a>
  <TopBar />
  <div class="mx-auto flex w-full max-w-[1600px] flex-1 flex-col gap-4 px-3 py-4 lg:flex-row lg:px-6">
    <SideNav />
    <main id="content" class="min-w-0 flex-1 pb-10">
      {@render children()}
    </main>
  </div>
  <footer class="border-t border-border bg-surface">
    <div
      class="mx-auto flex w-full max-w-[1600px] flex-col gap-4 px-3 py-5 text-xs text-muted sm:flex-row sm:items-start sm:justify-between lg:px-6"
    >
      <div class="space-y-1">
        <p class="font-medium text-text">{copy.footer.team}</p>
        <p>{copy.footer.note}</p>
        <p>{copy.footer.lead}, {copy.footer.role}</p>
      </div>
      <div class="space-y-1">
        <p class="font-medium text-text">{copy.footer.contacts}</p>
        <p>
          <button
            type="button"
            class="underline underline-offset-2 hover:text-accent"
            title={copy.common.copy}
            onclick={() => void copyContact(PHONE_RAW)}
            >{PHONE}</button
          >
          {#if copied === PHONE_RAW}
            <span class="ml-1 text-success" aria-live="polite">{copy.common.copied}</span>
          {/if}
        </p>
        <p>
          <button
            type="button"
            class="underline underline-offset-2 hover:text-accent"
            title={copy.common.copy}
            onclick={() => void copyContact(EMAIL)}
            >{EMAIL}</button
          >
          {#if copied === EMAIL}
            <span class="ml-1 text-success" aria-live="polite">{copy.common.copied}</span>
          {/if}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-x-4 gap-y-1 sm:justify-end">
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
        <a class="underline underline-offset-2 hover:text-accent" href="#/cookies">{copy.cookie.cookiePolicy}</a>
        <a class="underline underline-offset-2 hover:text-accent" href="#/privacy">{copy.cookie.policy}</a>
      </div>
    </div>
  </footer>
  <CookieConsent />
</div>
