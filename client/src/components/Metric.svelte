<script lang="ts">
  type Tone = 'default' | 'danger' | 'success' | 'warning';

  let {
    label,
    value,
    hint = '',
    tip = '',
    tone = 'default',
  }: { label: string; value: string; hint?: string; tip?: string; tone?: Tone } = $props();

  let hovered = $state(false);
  let pinned = $state(false);

  const open = $derived(hovered || pinned);
  const tipID = $derived(`metric-tip-${label.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`);

  const valueClass = $derived(
    tone === 'danger'
      ? 'text-danger'
      : tone === 'success'
        ? 'text-success'
        : tone === 'warning'
          ? 'text-warning'
          : 'text-text',
  );
</script>

<div class="rounded-xl border border-border bg-surface px-4 py-3.5">
  {#if tip}
    <button
      type="button"
      class="group -mx-2 flex min-h-11 items-center gap-1.5 rounded px-2 text-left text-[11px] font-medium tracking-wide text-muted uppercase hover:text-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
      aria-expanded={open}
      aria-describedby={open ? tipID : undefined}
      onmouseenter={() => (hovered = true)}
      onmouseleave={() => (hovered = false)}
      onclick={() => (pinned = !pinned)}
    >
      <span class="underline decoration-dotted decoration-muted/70 underline-offset-4">{label}</span>
      <span
        class="grid h-5 w-5 shrink-0 place-items-center rounded-full border border-muted/40 text-[10px] leading-none text-muted transition group-hover:border-accent group-hover:text-accent"
        aria-hidden="true"
      >
        ?
      </span>
    </button>
  {:else}
    <div class="text-[11px] font-medium tracking-wide text-muted uppercase">{label}</div>
  {/if}
  <div class={`mt-1.5 text-[26px] leading-none font-semibold tabular-nums ${valueClass}`}>
    {value}
  </div>
  {#if hint}
    <div class="mt-1.5 text-xs text-muted">{hint}</div>
  {/if}
  {#if tip && open}
    <p
      id={tipID}
      role="tooltip"
      class="mt-2 rounded-lg border border-border bg-surface-2 p-2 text-[11px] leading-relaxed text-muted"
    >
      {tip}
    </p>
  {/if}
</div>
