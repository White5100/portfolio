<script lang="ts">
  import { onMount } from 'svelte';
  import { copy } from '../lib/i18n';
  import { installState } from '../lib/install.svelte';

  onMount(() => {
    installState.init();
  });

  async function install(): Promise<void> {
    await installState.prompt();
  }
</script>

{#if !installState.standalone}
  <article class="rounded-xl border border-border bg-surface p-4">
    <h2 class="text-sm font-semibold">{copy.about.installTitle}</h2>
    <p class="mt-1 text-sm leading-relaxed text-muted">{copy.about.installHint}</p>
    {#if installState.installed}
      <p class="mt-3 text-sm font-medium text-success">{copy.about.installed}</p>
    {:else if installState.available}
      <button
        type="button"
        class="mt-3 rounded-lg bg-accent px-3 py-2 text-sm font-medium text-bg transition hover:opacity-90"
        onclick={install}
      >
        {copy.install.download}
      </button>
    {:else}
      <p class="mt-2 text-xs text-muted">
        {installState.ios ? copy.about.installIOS : copy.about.installManual}
      </p>
    {/if}
  </article>
{/if}
