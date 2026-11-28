<script lang="ts">
  import { copy } from '../lib/i18n';
  import { navigate } from '../lib/router.svelte';

  let { label = copy.common.back }: { label?: string } = $props();

  function goBack(): void {
    // Prefer real browser history so the button returns to the previous screen,
    // not always to the map. A direct open has nothing to go back to.
    if (typeof window !== 'undefined' && window.history.length > 1) {
      window.history.back();
      return;
    }
    navigate('/');
  }
</script>

<button
  type="button"
  class="-ml-2 inline-flex items-center gap-1.5 rounded-lg px-2 py-1.5 text-sm text-muted transition hover:bg-surface-2 hover:text-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
  aria-label={label}
  onclick={goBack}
>
  <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
    <path d="M15 18l-6-6 6-6" stroke-linecap="round" stroke-linejoin="round" />
  </svg>
  <span>{label}</span>
</button>
