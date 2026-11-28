<script lang="ts">
  import { onMount } from 'svelte';

  type NetworkRoute = {
    number: string;
    name: string;
    from: string;
    to: string;
    geometry: [number, number][];
    stops: { name: string; lon: number; lat: number }[];
  };

  let { routes, selected, onselect }: {
    routes: NetworkRoute[];
    selected: string;
    onselect: (value: string) => void;
  } = $props();

  const ZOOM = 13;
  const TILE = 256;
  const TILE_COUNT = 2 ** ZOOM;
  const VIEW_W = 1000;
  const SPRITE = { x: 5760, y: 2314, w: 15, h: 9 };
  let frameW = $state(1000);
  let frameH = $state(600);
  const aspect = $derived(frameH > 0 ? frameW / frameH : 5 / 3);
  const VIEW_H = $derived(VIEW_W / aspect);

  function worldX(lon: number): number {
    return ((lon + 180) / 360) * TILE_COUNT * TILE;
  }
  function worldY(lat: number): number {
    const rad = (lat * Math.PI) / 180;
    return ((1 - Math.log(Math.tan(rad) + 1 / Math.cos(rad)) / Math.PI) / 2) * TILE_COUNT * TILE;
  }

  const dataBounds = $derived.by(() => {
    let minX = Number.POSITIVE_INFINITY;
    let maxX = Number.NEGATIVE_INFINITY;
    let minY = Number.POSITIVE_INFINITY;
    let maxY = Number.NEGATIVE_INFINITY;
    for (const route of routes) {
      for (const [lon, lat] of route.geometry) {
        const x = worldX(lon);
        const y = worldY(lat);
        minX = Math.min(minX, x);
        maxX = Math.max(maxX, x);
        minY = Math.min(minY, y);
        maxY = Math.max(maxY, y);
      }
    }
    const spanX = Math.max(maxX - minX, 1);
    const spanY = Math.max(maxY - minY, 1);
    const width = Math.max(spanX, spanY * aspect) * 1.06;
    const height = width / aspect;
    const cx = (minX + maxX) / 2;
    const cy = (minY + maxY) / 2;
    return { minX: cx - width / 2, minY: cy - height / 2, width, height };
  });

  function project(lon: number, lat: number): { x: number; y: number } {
    return {
      x: ((worldX(lon) - dataBounds.minX) / dataBounds.width) * VIEW_W,
      y: ((worldY(lat) - dataBounds.minY) / dataBounds.height) * VIEW_H,
    };
  }

  const sprite = $derived.by(() => {
    const scale = VIEW_W / dataBounds.width;
    return {
      x: (SPRITE.x * TILE - dataBounds.minX) * scale,
      y: (SPRITE.y * TILE - dataBounds.minY) * scale,
      width: SPRITE.w * TILE * scale,
      height: SPRITE.h * TILE * scale,
    };
  });

  const palette = ['#0d4cd3', '#c5221f', '#147a45', '#9a5b00', '#7a3ec8', '#0f766e', '#b45309', '#1d4ed8'];

  const drawn = $derived(
    routes.map((route, index) => ({
      ...route,
      color: palette[index % palette.length],
      points: route.geometry.map(([lon, lat]) => project(lon, lat)),
      stopPoints: route.stops.map((stop) => ({ ...stop, ...project(stop.lon, stop.lat) })),
      active: selected === route.number,
    })),
  );

  let scale = $state(1);
  let tx = $state(0);
  let ty = $state(0);
  let dragging = $state(false);
  let container: HTMLDivElement;
  let drag = { clientX: 0, clientY: 0, tx: 0, ty: 0 };

  function clampView(): void {
    tx = Math.min(0, Math.max(VIEW_W * (1 - scale), tx));
    ty = Math.min(0, Math.max(VIEW_H * (1 - scale), ty));
  }
  function resetView(): void {
    scale = 1;
    tx = 0;
    ty = 0;
  }
  function toSvg(event: PointerEvent): { x: number; y: number } {
    const rect = container.getBoundingClientRect();
    return { x: ((event.clientX - rect.left) / rect.width) * VIEW_W, y: ((event.clientY - rect.top) / rect.height) * VIEW_H };
  }
  function zoomAt(point: { x: number; y: number }, factor: number): void {
    const next = Math.min(10, Math.max(1, scale * factor));
    const k = next / scale;
    tx = point.x - (point.x - tx) * k;
    ty = point.y - (point.y - ty) * k;
    scale = next;
    clampView();
  }
  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0) return;
    const target = event.target as HTMLElement | null;
    if (target?.closest('button, a, path[data-route]')) return;
    dragging = true;
    drag = { clientX: event.clientX, clientY: event.clientY, tx, ty };
    container.setPointerCapture(event.pointerId);
  }
  function onPointerMove(event: PointerEvent): void {
    if (!dragging) return;
    const rect = container.getBoundingClientRect();
    tx = drag.tx + ((event.clientX - drag.clientX) / rect.width) * VIEW_W;
    ty = drag.ty + ((event.clientY - drag.clientY) / rect.height) * VIEW_H;
    clampView();
  }
  function onPointerUp(event: PointerEvent): void {
    dragging = false;
    if (container.hasPointerCapture(event.pointerId)) container.releasePointerCapture(event.pointerId);
  }

  onMount(() => {
    const element = container;
    const wheel = (event: WheelEvent): void => {
      event.preventDefault();
      zoomAt(toSvg(event as unknown as PointerEvent), event.deltaY < 0 ? 1.2 : 1 / 1.2);
    };
    element.addEventListener('wheel', wheel, { passive: false });
    return () => element.removeEventListener('wheel', wheel);
  });
</script>

<div
  bind:this={container}
  bind:clientWidth={frameW}
  bind:clientHeight={frameH}
  class="relative h-[52vh] min-h-[320px] touch-none overflow-hidden rounded-xl border border-border bg-map-bg sm:h-[620px]"
  role="application"
  aria-label="Карта реальной автобусной сети Сургута"
  class:cursor-grabbing={dragging}
  class:cursor-grab={!dragging}
  onpointerdown={onPointerDown}
  onpointermove={onPointerMove}
  onpointerup={onPointerUp}
  onpointercancel={onPointerUp}
>
  <svg viewBox={`0 0 ${VIEW_W} ${VIEW_H}`} preserveAspectRatio="xMidYMid slice" class="h-full w-full select-none">
    <rect width={VIEW_W} height={VIEW_H} fill="var(--color-map-bg)" />
    <g transform={`translate(${tx} ${ty}) scale(${scale})`}>
      <g style="filter:saturate(0.35) contrast(0.96) brightness(1.04)">
        <image href="/map/surgut-network.webp" x={sprite.x} y={sprite.y} width={sprite.width} height={sprite.height} preserveAspectRatio="none" />
      </g>
      {#each drawn as route (route.number)}
        <path
          data-route={route.number}
          d={`M ${route.points.map((p) => `${p.x} ${p.y}`).join(' L ')}`}
          fill="none"
          stroke={route.color}
          stroke-width={route.active ? 6 : 2.2}
          stroke-linecap="round"
          stroke-linejoin="round"
          opacity={route.active || selected === '' ? 0.95 : 0.18}
          vector-effect="non-scaling-stroke"
          style="cursor:pointer"
          role="button"
          tabindex="0"
          aria-label={`Маршрут ${route.number}`}
          onclick={() => onselect(route.number)}
          onkeydown={(event) => {
            if (event.key === 'Enter' || event.key === ' ') onselect(route.number);
          }}
        >
          <title>{route.number}: {route.from} — {route.to}</title>
        </path>
      {/each}
      {#each drawn.filter((route) => route.active) as route (route.number)}
        {#each route.stopPoints as stop (stop.name + stop.lon)}
          <circle cx={stop.x} cy={stop.y} r="4" fill="#ffffff" stroke={route.color} stroke-width="2.5" vector-effect="non-scaling-stroke" />
        {/each}
      {/each}
    </g>
  </svg>

  <div class="absolute top-2 right-2 flex flex-col gap-1">
    <button type="button" aria-label="Приблизить" class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-surface text-base text-text shadow-sm hover:bg-surface-2" onclick={() => zoomAt({ x: VIEW_W / 2, y: VIEW_H / 2 }, 1.3)}>+</button>
    <button type="button" aria-label="Отдалить" class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-surface text-base text-text shadow-sm hover:bg-surface-2" onclick={() => zoomAt({ x: VIEW_W / 2, y: VIEW_H / 2 }, 1 / 1.3)}>−</button>
    <button type="button" aria-label="Сбросить вид" class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-surface text-[11px] text-text shadow-sm hover:bg-surface-2" onclick={resetView}>1:1</button>
  </div>

  <div class="absolute bottom-3 left-3 rounded-lg border border-border bg-surface/95 px-3 py-2 text-[11px] text-muted shadow-sm">
    Реальная сеть · Официальный портал Сургута · © OpenStreetMap contributors
  </div>
</div>
