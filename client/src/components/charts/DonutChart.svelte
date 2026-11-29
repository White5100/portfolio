<script lang="ts">
type Segment = {
  label: string;
  value: number;
  color: string;
};

type Props = {
  title?: string;
  segments?: Segment[];
  centerValue?: string;
  centerLabel?: string;
  size?: number;
};

let {
  title = '',
  segments = [],
  centerValue = '',
  centerLabel = '',
  size = 140,
}: Props = $props();

const total = $derived(Math.max(1, segments.reduce((sum, segment) => sum + segment.value, 0)));
const radius = 46;
const circumference = 2 * Math.PI * radius;

const arcs = $derived.by(() => {
  let offset = 0;
  return segments.map((segment) => {
    const length = (segment.value / total) * circumference;
    const arc = { ...segment, length, offset };
    offset += length;
    return arc;
  });
});
</script>

<div class="space-y-2">
  {#if title}
    <h3 class="text-xs font-semibold text-text">{title}</h3>
  {/if}
  <div class="flex items-center gap-4">
    <svg viewBox="0 0 120 120" width={size} height={size} class="shrink-0" role="img" aria-label={title}>
      <circle cx="60" cy="60" r={radius} fill="none" stroke="var(--color-surface-2)" stroke-width="14" />
      <g transform="rotate(-90 60 60)">
        {#each arcs as arc (arc.label)}
          {#if arc.value > 0}
            <circle
              cx="60"
              cy="60"
              r={radius}
              fill="none"
              stroke={arc.color}
              stroke-width="14"
              stroke-dasharray={`${arc.length} ${circumference - arc.length}`}
              stroke-dashoffset={-arc.offset}
              stroke-linecap="butt"
            >
              <title>{arc.label}: {arc.value}</title>
            </circle>
          {/if}
        {/each}
      </g>
      <text
        x="60"
        y="57"
        text-anchor="middle"
        dominant-baseline="middle"
        font-size="18"
        font-weight="600"
        fill="var(--color-text)"
      >
        {centerValue}
      </text>
      <text
        x="60"
        y="73"
        text-anchor="middle"
        dominant-baseline="middle"
        font-size="8"
        fill="var(--color-muted)"
      >
        {centerLabel}
      </text>
    </svg>
    <ul class="min-w-0 space-y-1 text-[11px]">
      {#each segments as segment (segment.label)}
        <li class="flex items-center gap-2">
          <span class="h-2 w-2 shrink-0 rounded-full" style={`background:${segment.color}`}></span>
          <span class="min-w-0 truncate text-muted">{segment.label}</span>
          <span class="ml-auto tabular-nums text-text">{segment.value}</span>
        </li>
      {/each}
    </ul>
  </div>
</div>
