<script lang="ts">
  import { onMount } from 'svelte';
  import { copy } from '../lib/i18n';

  type InstallPrompt = Event & {
    prompt: () => Promise<void>;
    userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
  };

  let promptEvent = $state<InstallPrompt | null>(null);
  let installed = $state(false);
  let standalone = $state(false);
  let isIOS = $state(false);

  onMount(() => {
    const navigatorWithStandalone = navigator as Navigator & { standalone?: boolean };
    standalone =
      window.matchMedia('(display-mode: standalone)').matches ||
      navigatorWithStandalone.standalone === true;
    isIOS = /iPad|iPhone|iPod/.test(navigator.userAgent);

    function onBeforeInstall(event: Event) {
      event.preventDefault();
      promptEvent = event as InstallPrompt;
    }

    function onInstalled() {
      installed = true;
      promptEvent = null;
    }

    window.addEventListener('beforeinstallprompt', onBeforeInstall);
    window.addEventListener('appinstalled', onInstalled);
    return () => {
      window.removeEventListener('beforeinstallprompt', onBeforeInstall);
      window.removeEventListener('appinstalled', onInstalled);
    };
  });

  async function install(): Promise<void> {
    const event = promptEvent;
    if (!event) {
      return;
    }
    await event.prompt();
    await event.userChoice;
    promptEvent = null;
  }
</script>

{#if !standalone}
  <article class="rounded-xl border border-border bg-surface p-4">
    <h2 class="text-sm font-semibold">{copy.about.installTitle}</h2>
    <p class="mt-1 text-sm leading-relaxed text-muted">{copy.about.installHint}</p>
    {#if installed}
      <p class="mt-3 text-sm font-medium text-success">{copy.about.installed}</p>
    {:else if promptEvent}
      <button
        type="button"
        class="mt-3 rounded-lg bg-accent px-3 py-2 text-sm font-medium text-bg transition hover:opacity-90"
        onclick={install}
      >
        {copy.about.install}
      </button>
    {:else}
      <p class="mt-2 text-xs text-muted">
        {isIOS ? copy.about.installIOS : copy.about.installManual}
      </p>
    {/if}
  </article>
{/if}
