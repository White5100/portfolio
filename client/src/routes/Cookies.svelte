<script lang="ts">
  import BackButton from '../components/BackButton.svelte';
  import {
    clearConsent,
    readConsent,
    saveConsent,
    type ConsentValue,
  } from '../lib/consent';
  import { copy } from '../lib/i18n';

  type TabID = 'settings' | 'policy';

  const tabs = $derived([
    { id: 'settings' as const, label: copy.cookiePage.tabSettings },
    { id: 'policy' as const, label: copy.cookiePage.tabPolicy },
  ]);

  const rows = $derived([
    {
      name: copy.cookiePage.consentName,
      purpose: copy.cookiePage.consentPurpose,
      term: copy.cookiePage.consentTerm,
    },
    {
      name: copy.cookiePage.storageName,
      purpose: copy.cookiePage.storagePurpose,
      term: copy.cookiePage.storageTerm,
    },
  ]);

  let active = $state<TabID>('settings');
  let consent = $state<ConsentValue | null>(null);
  let tablist: HTMLDivElement | undefined = $state();

  function refresh(): void {
    consent = readConsent();
  }

  function choose(value: ConsentValue): void {
    saveConsent(value);
    refresh();
  }

  function reset(): void {
    clearConsent();
    refresh();
  }

  function onTabKeydown(event: KeyboardEvent): void {
    if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') {
      return;
    }
    event.preventDefault();
    const index = tabs.findIndex((tab) => tab.id === active);
    const step = event.key === 'ArrowRight' ? 1 : -1;
    const next = tabs[(index + step + tabs.length) % tabs.length];
    if (next === undefined) {
      return;
    }
    active = next.id;
    tablist?.querySelector<HTMLButtonElement>(`#cookie-tab-${next.id}`)?.focus();
  }

  refresh();
</script>

<section class="space-y-4">
  <BackButton label={copy.cookiePage.back} />

  <header>
    <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.cookiePage.title}</h1>
    <p class="mt-1 text-sm text-muted">{copy.cookiePage.subtitle}</p>
  </header>

  <div
    class="flex gap-1 rounded-xl border border-border bg-surface p-1"
    role="tablist"
    aria-label={copy.cookiePage.tabsLabel}
    tabindex="-1"
    bind:this={tablist}
    onkeydown={onTabKeydown}
  >
    {#each tabs as tab}
      <button
        type="button"
        role="tab"
        id={`cookie-tab-${tab.id}`}
        aria-selected={active === tab.id}
        aria-controls={`cookie-panel-${tab.id}`}
        tabindex={active === tab.id ? 0 : -1}
        class="flex-1 rounded-lg px-3 py-2 text-xs font-medium transition {active === tab.id
          ? 'bg-accent-soft text-accent'
          : 'text-muted hover:bg-surface-2 hover:text-text'}"
        onclick={() => {
          active = tab.id;
        }}
      >
        {tab.label}
      </button>
    {/each}
  </div>

  {#if active === 'settings'}
    <div
      id="cookie-panel-settings"
      role="tabpanel"
      aria-labelledby="cookie-tab-settings"
      class="rounded-xl border border-border bg-surface p-4"
    >
      <div class="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold">{copy.cookiePage.manageTitle}</h2>
          <p class="mt-1 text-xs text-muted">{copy.cookiePage.manageHint}</p>
        </div>
        <span class="rounded-md border border-border bg-surface-2 px-2 py-1 text-[11px] text-muted">
          {copy.cookiePage.current}:
          {consent === 'all'
            ? copy.cookiePage.accepted
            : consent === 'necessary'
              ? copy.cookiePage.necessaryOnly
              : copy.cookiePage.notChosen}
        </span>
      </div>
      <div class="mt-3 flex flex-wrap gap-2">
        <button
          type="button"
          class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white transition hover:bg-accent/90"
          onclick={() => choose('all')}
        >
          {copy.cookiePage.allowAll}
        </button>
        <button
          type="button"
          class="rounded-lg border border-border bg-surface px-4 py-2 text-sm text-text transition hover:bg-surface-2"
          onclick={() => choose('necessary')}
        >
          {copy.cookiePage.allowNecessary}
        </button>
        <button
          type="button"
          class="rounded-lg border border-border bg-surface px-4 py-2 text-sm text-muted transition hover:bg-surface-2 hover:text-text"
          onclick={reset}
        >
          {copy.cookiePage.clear}
        </button>
      </div>
      <p class="mt-2 text-[11px] leading-relaxed text-muted">{copy.cookiePage.clearHint}</p>
      <p class="mt-2 text-[11px] leading-relaxed text-muted">{copy.cookie.rights}</p>
    </div>
  {:else}
    <div
      id="cookie-panel-policy"
      role="tabpanel"
      aria-labelledby="cookie-tab-policy"
      class="space-y-4"
    >
      <article class="rounded-xl border border-border bg-surface p-4">
        <p class="text-sm leading-relaxed text-muted">{copy.cookiePage.intro}</p>
        <p class="mt-2 text-[11px] leading-relaxed text-muted">{copy.cookie.law}</p>
      </article>

      <div class="rounded-xl border border-border bg-surface">
        <h2 class="border-b border-border px-4 py-3 text-sm font-semibold">
          {copy.cookiePage.tableTitle}
        </h2>
        <div class="divide-y divide-border">
          {#each rows as row}
            <div class="p-4 text-xs">
              <div class="font-mono text-[11px] break-all text-text">{row.name}</div>
              <p class="mt-1 leading-relaxed text-muted">{row.purpose}</p>
              <p class="mt-1 text-[11px] text-muted">{copy.cookiePage.term}: {row.term}</p>
            </div>
          {/each}
        </div>
      </div>

      <article class="rounded-xl border border-border bg-surface p-4">
        <h2 class="text-sm font-semibold">{copy.cookiePage.moreTitle}</h2>
        <p class="mt-1 text-sm leading-relaxed text-muted">{copy.cookiePage.moreText}</p>
        <a class="mt-2 inline-block text-sm text-accent underline underline-offset-2" href="#/privacy">
          {copy.cookiePage.privacyLink}
        </a>
      </article>
    </div>
  {/if}
</section>
