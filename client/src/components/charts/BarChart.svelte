<script lang="ts">
type Item = {
  label: string;
  value: number;
  color?: string;
  hint?: string;
};

type Props = {
  title?: string;
  items?: Item[];
  unit?: string;
  max?: number;
  compact?: boolean;
  empty?: string;
};

let { title = '', items = [], unit = '', max, compact = false, empty = '—' }: Props = $props();

const peak = $derived(Math.max(max ?? 0, ...items.map((item) => item.value), 1));

function width(value: number): string {
  if (value <= 0) {
    return '0%';
  }
  return `${Math.max(2, (value / peak) * 100)}%`;
}
</script>

<div class={compact ? 'space-y-1.5' : 'space-y-2.5'}>
  {#if title}
    <h3 class="text-xs font-semibold text-text">{title}</h3>
  {/if}
  {#if items.length === 0}
    <p class="text-[11px] text-muted">{empty}</p>
  {:else}
    {#each items as item (item.label)}
      <div class={compact ? 'space-y-0.5' : 'space-y-1'}>
        <div class="flex items-baseline justify-between gap-2 text-[11px]">
          <span class="min-w-0 truncate text-muted" title={item.label}>{item.label}</span>
          <span class="shrink-0 tabular-nums text-text">
            {item.value}{unit}
          </span>
        </div>
        <div class={compact ? 'h-1.5 overflow-hidden rounded-full bg-surface-2' : 'h-2 overflow-hidden rounded-full bg-surface-2'}>
          <div
            class="h-full rounded-full transition-[width] duration-300"
            style={`width:${width(item.value)};background:${item.color ?? 'var(--color-accent)'}`}
          ></div>
        </div>
        {#if item.hint}
          <p class="text-[10px] text-muted">{item.hint}</p>
        {/if}
      </div>
    {/each}
  {/if}
</div>
