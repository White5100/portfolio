<script lang="ts">
  type Tone = 'default' | 'danger' | 'success' | 'warning';

  let {
    label,
    value,
    hint = '',
    tone = 'default',
  }: { label: string; value: string; hint?: string; tone?: Tone } = $props();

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
  <div class="text-[11px] font-medium tracking-wide text-muted uppercase">{label}</div>
  <div class={`mt-1.5 text-[26px] leading-none font-semibold tabular-nums ${valueClass}`}>
    {value}
  </div>
  {#if hint}
    <div class="mt-1.5 text-xs text-muted">{hint}</div>
  {/if}
</div>
