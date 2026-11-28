<script lang="ts">
  import { onMount } from 'svelte';
  import { copy } from '../lib/i18n';
  import type { EventItem, Point, Route } from '../lib/types';

  type Props = {
    routes?: Route[];
    buses?: Point[];
    track?: Point[];
    events?: EventItem[];
    height?: string;
    selectedVehicle?: string;
    onselect?: (vehicleID: string) => void;
    deviationThresholdM?: number;
    highlightRoute?: string;
  };

  let {
    routes = [],
    buses = [],
    track = [],
    events = [],
    height = '520px',
    selectedVehicle = '',
    onselect = () => {},
    deviationThresholdM = 0,
    highlightRoute = '',
  }: Props = $props();

  const ZOOM = 13;
  const TILE = 256;
  const TILE_COUNT = 2 ** ZOOM;
  const VIEW_W = 1000;
  let frameW = $state(1000);
  let frameH = $state(600);

  const aspect = $derived(frameH > 0 ? frameW / frameH : 5 / 3);
  const VIEW_H = $derived(VIEW_W / aspect);

  const fallback = { minLon: 73.36, maxLon: 73.43, minLat: 61.235, maxLat: 61.27 };

  function worldX(lon: number): number {
    return ((lon + 180) / 360) * TILE_COUNT * TILE;
  }

  function worldY(lat: number): number {
    const rad = (lat * Math.PI) / 180;
    const mercator = Math.log(Math.tan(rad) + 1 / Math.cos(rad));
    return ((1 - mercator / Math.PI) / 2) * TILE_COUNT * TILE;
  }

  const dataBounds = $derived.by(() => {
    const coords: [number, number][] = [];
    for (const route of routes) {
      coords.push(...route.geometry);
    }
    for (const point of track) {
      coords.push([point.lon, point.lat]);
    }
    for (const bus of buses) {
      coords.push([bus.lon, bus.lat]);
    }
    if (coords.length === 0) {
      return null;
    }
    let minX = Number.POSITIVE_INFINITY;
    let maxX = Number.NEGATIVE_INFINITY;
    let minY = Number.POSITIVE_INFINITY;
    let maxY = Number.NEGATIVE_INFINITY;
    for (const [lon, lat] of coords) {
      const x = worldX(lon);
      const y = worldY(lat);
      minX = Math.min(minX, x);
      maxX = Math.max(maxX, x);
      minY = Math.min(minY, y);
      maxY = Math.max(maxY, y);
    }
    return { minX, maxX, minY, maxY };
  });

  const view = $derived.by(() => {
    const base = dataBounds
      ? dataBounds
      : {
          minX: worldX(fallback.minLon),
          maxX: worldX(fallback.maxLon),
          minY: worldY(fallback.maxLat),
          maxY: worldY(fallback.minLat),
        };
    const wantedW = Math.max(base.maxX - base.minX, 1) * 1.16;
    const wantedH = Math.max(base.maxY - base.minY, 1) * 1.16;
    const width = Math.max(wantedW, wantedH * aspect);
    const height = width / aspect;
    const cx = (base.minX + base.maxX) / 2;
    const cy = (base.minY + base.maxY) / 2;
    return {
      minX: cx - width / 2,
      minY: cy - height / 2,
      width,
      height,
    };
  });

  function project(lon: number, lat: number): { x: number; y: number } {
    return {
      x: ((worldX(lon) - view.minX) / view.width) * VIEW_W,
      y: ((worldY(lat) - view.minY) / view.height) * VIEW_H,
    };
  }

  const SPRITE = { x: 5760, y: 2314, w: 15, h: 9 };

  const sprite = $derived.by(() => {
    const scale = VIEW_W / view.width;
    return {
      x: (SPRITE.x * TILE - view.minX) * scale,
      y: (SPRITE.y * TILE - view.minY) * scale,
      width: SPRITE.w * TILE * scale,
      height: SPRITE.h * TILE * scale,
    };
  });

  const routePaths = $derived(
    routes.map((route) => ({
      id: route.id,
      name: route.name,
      points: route.geometry.map(([lon, lat]) => project(lon, lat)),
      stops: route.stops.map((stop) => ({ ...stop, ...project(stop.lon, stop.lat) })),
    })),
  );

  const trackPath = $derived(track.map((point) => project(point.lon, point.lat)));

  function segmentDistanceMeters(lon: number, lat: number, a: [number, number], b: [number, number]): number {
    const cos = Math.cos((lat * Math.PI) / 180);
    const px = (lon - a[0]) * cos;
    const py = lat - a[1];
    const bx = (b[0] - a[0]) * cos;
    const by = b[1] - a[1];
    const length = bx * bx + by * by;
    const t = length === 0 ? 0 : Math.max(0, Math.min(1, (px * bx + py * by) / length));
    const dx = px - bx * t;
    const dy = py - by * t;
    return Math.sqrt(dx * dx + dy * dy) * 111320;
  }

  function distanceToRoutes(lon: number, lat: number): number {
    let best = Number.POSITIVE_INFINITY;
    for (const route of routes) {
      for (let i = 1; i < route.geometry.length; i += 1) {
        const distance = segmentDistanceMeters(lon, lat, route.geometry[i - 1], route.geometry[i]);
        if (distance < best) {
          best = distance;
        }
      }
    }
    return best;
  }

  const trackOff = $derived(
    deviationThresholdM > 0 && routes.length > 0
      ? track.map((point) => distanceToRoutes(point.lon, point.lat) > deviationThresholdM)
      : [],
  );
  const busMarkers = $derived(
    buses.map((bus) => ({ ...bus, ...project(bus.lon, bus.lat), forward: isForward(bus) })),
  );

  const eventMarkers = $derived(
    events.flatMap((event) => {
      const bus =
        buses.find((item) => item.vehicle_id === event.vehicle_id) ??
        nearestByTime(track, event.start_ts);
      if (!bus) {
        return [];
      }
      return [{ ...event, ...project(bus.lon, bus.lat) }];
    }),
  );

  function nearestByTime(points: Point[], ts: string): Point | null {    const target = new Date(ts).getTime();
    if (Number.isNaN(target) || points.length === 0) {
      return null;
    }
    let best = points[0];
    let bestDelta = Math.abs(new Date(best.ts).getTime() - target);
    for (const point of points) {
      const delta = Math.abs(new Date(point.ts).getTime() - target);
      if (delta < bestDelta) {
        best = point;
        bestDelta = delta;
      }
    }
    return best;
  }

  function isForward(bus: Point): boolean {
    const route = routes.find((item) => item.id === bus.route_id);
    if (!route || route.geometry.length < 2) {
      return true;
    }
    let best = Number.POSITIVE_INFINITY;
    let index = 0;
    for (let i = 0; i < route.geometry.length; i += 1) {
      const [lon, lat] = route.geometry[i];
      const dx = (lon - bus.lon) * Math.cos((bus.lat * Math.PI) / 180);
      const dy = lat - bus.lat;
      const distance = dx * dx + dy * dy;
      if (distance < best) {
        best = distance;
        index = i;
      }
    }
    const current = route.geometry[index];
    const next = route.geometry[Math.min(index + 1, route.geometry.length - 1)];
    const bearing =
      (Math.atan2(
        (next[0] - current[0]) * Math.cos((current[1] * Math.PI) / 180),
        next[1] - current[1],
      ) *
        180) /
      Math.PI;
    const diff = ((bus.course - bearing + 540) % 360) - 180;
    return Math.abs(diff) < 90;
  }

  let scale = $state(1);
  let tx = $state(0);
  let ty = $state(0);
  let dragging = $state(false);
  let container: HTMLDivElement;
  let drag = { clientX: 0, clientY: 0, tx: 0, ty: 0 };
  let hovered = $state<string>('');

  onMount(() => {
    const element = container;
    const wheel = (event: WheelEvent): void => onWheel(event);
    element.addEventListener('wheel', wheel, { passive: false });
    return () => element.removeEventListener('wheel', wheel);
  });

  function clampView(): void {
    const minTx = VIEW_W * (1 - scale);
    const minTy = VIEW_H * (1 - scale);
    tx = Math.min(0, Math.max(minTx, tx));
    ty = Math.min(0, Math.max(minTy, ty));
  }

  function resetView(): void {
    scale = 1;
    tx = 0;
    ty = 0;
  }

  function toSvg(event: PointerEvent | WheelEvent): { x: number; y: number } {
    const rect = container.getBoundingClientRect();
    return {
      x: ((event.clientX - rect.left) / rect.width) * VIEW_W,
      y: ((event.clientY - rect.top) / rect.height) * VIEW_H,
    };
  }

  function zoomAt(point: { x: number; y: number }, factor: number): void {
    const next = Math.min(8, Math.max(1, scale * factor));
    const k = next / scale;
    tx = point.x - (point.x - tx) * k;
    ty = point.y - (point.y - ty) * k;
    scale = next;
    clampView();
  }

  function onWheel(event: WheelEvent): void {
    event.preventDefault();
    zoomAt(toSvg(event), event.deltaY < 0 ? 1.2 : 1 / 1.2);
  }

  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0) {
      return;
    }
    const target = event.target as HTMLElement | null;
    if (target?.closest('button, a')) {
      return;
    }
    dragging = true;
    drag = { clientX: event.clientX, clientY: event.clientY, tx, ty };
    container.setPointerCapture(event.pointerId);
  }

  function onPointerMove(event: PointerEvent): void {
    if (!dragging) {
      return;
    }
    const rect = container.getBoundingClientRect();
    tx = drag.tx + ((event.clientX - drag.clientX) / rect.width) * VIEW_W;
    ty = drag.ty + ((event.clientY - drag.clientY) / rect.height) * VIEW_H;
    clampView();
  }

  function onPointerUp(event: PointerEvent): void {
    dragging = false;
    if (container.hasPointerCapture(event.pointerId)) {
      container.releasePointerCapture(event.pointerId);
    }
  }

  const selectedBus = $derived(busMarkers.find((bus) => bus.vehicle_id === selectedVehicle) ?? null);
  const selectedBackward = $derived(selectedBus ? !selectedBus.forward : false);
  const hoveredBus = $derived(busMarkers.find((bus) => bus.vehicle_id === hovered) ?? null);

  function routeStroke(routeId: string): string {
    if (highlightRoute !== '' && routeId === highlightRoute && selectedBackward) {
      return 'var(--color-direction-back)';
    }
    return 'var(--color-route)';
  }
  const hoveredPos = $derived(
    hoveredBus
      ? {
          left: ((hoveredBus.x * scale + tx) / VIEW_W) * frameW,
          top: ((hoveredBus.y * scale + ty) / VIEW_H) * frameH,
        }
      : null,
  );
</script>

<div
  bind:this={container}
  bind:clientWidth={frameW}
  bind:clientHeight={frameH}
  class="relative h-[52vh] min-h-[320px] touch-none overflow-hidden rounded-xl border border-border bg-map-bg sm:h-[var(--map-h)]"
  style={`--map-h:${height}`}
  role="application"
  aria-label={copy.map.ariaLabel}
  onpointerdown={onPointerDown}
  onpointermove={onPointerMove}
  onpointerup={onPointerUp}
  onpointercancel={onPointerUp}
  class:cursor-grabbing={dragging}
  class:cursor-grab={!dragging}
>
  {#if routes.length === 0 && track.length === 0}
    <div class="flex h-full items-center justify-center text-sm text-muted">
      {copy.common.empty}
    </div>
  {:else}
    <svg
      viewBox={`0 0 ${VIEW_W} ${VIEW_H}`}
      preserveAspectRatio="xMidYMid slice"
      class="h-full w-full select-none"
      role="img"
      aria-label={copy.map.ariaLabel}
    >
      <rect width={VIEW_W} height={VIEW_H} fill="var(--color-map-bg)" />
      <g transform={`translate(${tx} ${ty}) scale(${scale})`}>
        <g style="filter:saturate(0.4) contrast(0.96) brightness(1.03)">
          <image
            href="/map/surgut-network.webp"
            x={sprite.x}
            y={sprite.y}
            width={sprite.width}
            height={sprite.height}
            preserveAspectRatio="none"
          />
        </g>

        {#each routePaths as route (route.id)}
          {@const dimmed = highlightRoute !== '' && route.id !== highlightRoute}
          <polyline
            points={route.points.map((point) => `${point.x},${point.y}`).join(' ')}
            fill="none"
            stroke="#ffffff"
            stroke-width={dimmed ? 6 : 10}
            stroke-linecap="round"
            stroke-linejoin="round"
            opacity={dimmed ? 0.35 : 1}
            vector-effect="non-scaling-stroke"
          />
          <polyline
            points={route.points.map((point) => `${point.x},${point.y}`).join(' ')}
            fill="none"
            stroke={routeStroke(route.id)}
            stroke-width={dimmed ? 2 : 5}
            stroke-linecap="round"
            stroke-linejoin="round"
            opacity={dimmed ? 0.25 : 1}
            vector-effect="non-scaling-stroke"
          />
          {#if !dimmed && (routes.length <= 6 || route.id === highlightRoute)}
            {#each route.stops as stop (stop.id)}
              <circle
                cx={stop.x}
                cy={stop.y}
                r="6.5"
                fill="#ffffff"
                stroke={routeStroke(route.id)}
                stroke-width="3"
              />
            {/each}
          {:else if highlightRoute === ''}
            {#each route.stops as stop (stop.id)}
              <circle cx={stop.x} cy={stop.y} r="2" fill="var(--color-route)" opacity="0.45" />
            {/each}
          {/if}
        {/each}

        {#if trackPath.length > 1}
          <polyline
            points={trackPath.map((point) => `${point.x},${point.y}`).join(' ')}
            fill="none"
            stroke="#ffffff"
            stroke-width="9"
            stroke-linecap="round"
            stroke-linejoin="round"
            opacity="0.9"
          />
          <polyline
            points={trackPath.map((point) => `${point.x},${point.y}`).join(' ')}
            fill="none"
            stroke="var(--color-track)"
            stroke-width="4"
            stroke-dasharray="10 7"
            stroke-linecap="round"
            stroke-linejoin="round"
            vector-effect="non-scaling-stroke"
          />
        {/if}

        {#each trackPath as point, index}
          {#if index > 0 && (trackOff[index - 1] || trackOff[index])}
            <line
              x1={trackPath[index - 1].x}
              y1={trackPath[index - 1].y}
              x2={point.x}
              y2={point.y}
              stroke="var(--color-danger)"
              stroke-width="6"
              stroke-linecap="round"
              vector-effect="non-scaling-stroke"
            />
          {/if}
        {/each}

        {#each busMarkers as bus (bus.vehicle_id)}
          <g
            role="button"
            tabindex="0"
            aria-label={bus.vehicle_id}
            class="cursor-pointer"
            onpointerdown={(event) => event.stopPropagation()}
            onpointerenter={() => (hovered = bus.vehicle_id)}
            onpointerleave={() => (hovered = '')}
            onclick={() => onselect(bus.vehicle_id)}
            onkeydown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                onselect(bus.vehicle_id);
              }
            }}
          >
            <circle
              cx={bus.x}
              cy={bus.y}
              r={(bus.vehicle_id === selectedVehicle || bus.vehicle_id === hovered ? 12 : 9) / scale}
              fill={bus.forward ? 'var(--color-route)' : 'var(--color-direction-back)'}
              opacity="0.16"
            />
            <circle
              cx={bus.x}
              cy={bus.y}
              r={(bus.vehicle_id === selectedVehicle ? 7 : 5) / scale}
              fill={bus.forward ? 'var(--color-route)' : 'var(--color-direction-back)'}
              stroke="#ffffff"
              stroke-width={2 / scale}
            />
          </g>
        {/each}

        {#each eventMarkers as marker}
          <circle
            cx={marker.x}
            cy={marker.y}
            r={13 / scale}
            fill={marker.severity === 'critical'
              ? 'var(--color-danger)'
              : 'var(--color-warning)'}
            opacity="0.12"
          />
          <circle
            cx={marker.x}
            cy={marker.y}
            r={8 / scale}
            fill="none"
            stroke={marker.severity === 'critical'
              ? 'var(--color-danger)'
              : 'var(--color-warning)'}
            stroke-width={3 / scale}
          />
        {/each}
      </g>
    </svg>

    {#if hoveredBus && hoveredPos}
      <div
        class="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-[125%] rounded-lg border border-border bg-surface px-2.5 py-1.5 text-xs shadow-lg"
        style={`left:${hoveredPos.left}px; top:${hoveredPos.top}px`}
      >
        <div class="font-semibold text-text">{hoveredBus.vehicle_id}</div>
        <div class="text-[11px] text-muted">
          {Math.round(hoveredBus.speed_kmh)} {copy.common.kmh}
          {#if hoveredBus.route_id}
            · {hoveredBus.route_id}
          {/if}
        </div>
      </div>
    {/if}

    <div class="absolute top-2 right-2 flex flex-col gap-1">
      <button
        type="button"
        aria-label={copy.map.zoomIn}
        class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-surface text-base text-text shadow-sm hover:bg-surface-2"
        onclick={() => zoomAt({ x: VIEW_W / 2, y: VIEW_H / 2 }, 1.3)}
      >
        +
      </button>
      <button
        type="button"
        aria-label={copy.map.zoomOut}
        class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-surface text-base text-text shadow-sm hover:bg-surface-2"
        onclick={() => zoomAt({ x: VIEW_W / 2, y: VIEW_H / 2 }, 1 / 1.3)}
      >
        −
      </button>
      <button
        type="button"
        aria-label={copy.map.resetView}
        class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-surface text-[11px] text-text shadow-sm hover:bg-surface-2"
        onclick={resetView}
      >
        1:1
      </button>
    </div>

    <div
      class="absolute bottom-3 left-3 flex max-w-[calc(100%-1.5rem)] flex-wrap gap-x-3 gap-y-1 rounded-lg border border-border bg-surface/95 px-3 py-2 text-[11px] text-muted shadow-sm"
    >
      <span class="flex items-center gap-1.5">
        <span class="h-1 w-4 rounded-full bg-route"></span>{copy.map.planned}
      </span>
      <span class="flex items-center gap-1.5">
        <span class="h-0.5 w-4 border-t-2 border-dashed border-track"></span>{copy.map.track}
      </span>
      <span class="flex items-center gap-1.5">
        <span class="h-2 w-2 rounded-full border-2 border-route bg-surface"></span>{copy.map.stop}
      </span>
      <span class="flex items-center gap-1.5">
        <span class="h-2 w-2 rounded-full bg-route"></span>{copy.map.forward}
      </span>
      <span class="flex items-center gap-1.5">
        <span class="h-2 w-2 rounded-full bg-direction-back"></span>{copy.map.backward}
      </span>
      {#if deviationThresholdM > 0}
        <span class="flex items-center gap-1.5">
          <span class="h-1 w-4 rounded-full bg-danger"></span>{copy.map.deviation}
        </span>
      {/if}
    </div>

    <a
      class="absolute right-2 bottom-2 rounded bg-surface/90 px-1.5 py-0.5 text-[10px] text-muted hover:text-accent"
      href="https://www.openstreetmap.org/copyright"
      target="_blank"
      rel="noopener noreferrer"
    >
      {copy.map.attribution}
    </a>
  {/if}
</div>
