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

<div class="rounded-lg border border-border bg-surface p-4">
  <div class="text-[11px] uppercase tracking-wide text-muted">{label}</div>
  <div class={`mt-1 text-2xl font-semibold tabular-nums ${valueClass}`}>{value}</div>
  {#if hint}
    <div class="mt-1 text-xs text-muted">{hint}</div>
  {/if}
</div>
