<script lang="ts">
  import { copy } from '../../lib/i18n';

  type Row = {
    label: string;
    values: number[];
  };

  type Props = {
    title?: string;
    hint?: string;
    columns?: string[];
    rows?: Row[];
    unit?: string;
  };

  let { title = '', hint = '', columns = [], rows = [], unit = '' }: Props = $props();

  const peak = $derived(Math.max(1, ...rows.flatMap((row) => row.values)));
</script>

<div class="space-y-2">
  {#if title}
    <div>
      <h3 class="text-xs font-semibold text-text">{title}</h3>
      {#if hint}<p class="mt-0.5 text-[10px] text-muted">{hint}</p>{/if}
    </div>
  {/if}
  {#if rows.length === 0 || columns.length === 0}
    <p class="text-[11px] text-muted">{copy.charts.noData}</p>
  {:else}
    <div class="scroll-visible overflow-x-auto">
      <div
        class="grid min-w-[420px] gap-1 text-[10px]"
        style={`grid-template-columns: 96px repeat(${columns.length}, minmax(26px, 1fr));`}
      >
        <span></span>
        {#each columns as column}
          <span class="pb-1 text-center text-muted">{column}</span>
        {/each}
        {#each rows as row}
          <span class="truncate pr-1 text-muted" title={row.label}>{row.label}</span>
          {#each row.values as value, index}
            <span
              class="grid aspect-square place-items-center rounded-[3px] text-[9px] font-medium tabular-nums"
              style={`background:color-mix(in srgb, var(--color-accent) ${Math.round((value / peak) * 85)}%, var(--color-surface-2));color:${
                value / peak > 0.55 ? 'white' : 'var(--color-muted)'
              }`}
              title={`${row.label} · ${columns[index]}: ${value}${unit}`}
            >
              {value > 0 ? value : ''}
            </span>
          {/each}
        {/each}
      </div>
    </div>
    <div class="flex items-center justify-end gap-1 text-[10px] text-muted">
      <span>{copy.charts.heatmapLess}</span>
      {#each [0.15, 0.35, 0.55, 0.75, 0.95] as level}
        <span
          class="h-2.5 w-4 rounded-[2px]"
          style={`background:color-mix(in srgb, var(--color-accent) ${Math.round(level * 85)}%, var(--color-surface-2));`}
        ></span>
      {/each}
      <span>{copy.charts.heatmapMore}</span>
    </div>
  {/if}
</div>
