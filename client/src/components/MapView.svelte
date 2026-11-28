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
    onclear?: () => void;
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
    onclear = () => {},
    deviationThresholdM = 0,
    highlightRoute = '',
  }: Props = $props();

  const ZOOM = 13;
  const TILE = 256;
  const TILE_COUNT = 2 ** ZOOM;
  const VIEW_W = 1000;
  const MIN_SCALE = 1;
  const MAX_SCALE = 24;
  const KEY_PAN_PX = 90;  let frameW = $state(1000);
  let frameH = $state(600);

  const aspect = $derived(frameH > 0 ? frameW / frameH : 5 / 3);
  const VIEW_H = $derived(VIEW_W / aspect);
  // How many SVG units one CSS pixel covers. Marker radii are divided by this
  // and by the current zoom, so dots keep the same screen size at any zoom.
  const unit = $derived(VIEW_W / Math.max(frameW, 1));
  // The desktop viewport is much wider, so the same raster patch runs out of
  // detail sooner. Phones can go deeper before the basemap starts to blur.
  const maxScale = $derived(frameW >= 1024 ? 16 : MAX_SCALE);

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
    let sumX = 0;
    let sumY = 0;
    let count = 0;
    for (const [lon, lat] of coords) {
      const x = worldX(lon);
      const y = worldY(lat);
      minX = Math.min(minX, x);
      maxX = Math.max(maxX, x);
      minY = Math.min(minY, y);
      maxY = Math.max(maxY, y);
      sumX += x;
      sumY += y;
      count += 1;
    }
    return { minX, maxX, minY, maxY, cx: sumX / count, cy: sumY / count };
  });

  const view = $derived.by(() => {
    const base = dataBounds
      ? dataBounds
      : {
          minX: worldX(fallback.minLon),
          maxX: worldX(fallback.maxLon),
          minY: worldY(fallback.maxLat),
          maxY: worldY(fallback.minLat),
          cx: (worldX(fallback.minLon) + worldX(fallback.maxLon)) / 2,
          cy: (worldY(fallback.maxLat) + worldY(fallback.minLat)) / 2,
        };
    const wantedW = Math.max(base.maxX - base.minX, 1) * 1.16;
    const wantedH = Math.max(base.maxY - base.minY, 1) * 1.16;
    const width = Math.max(wantedW, wantedH * aspect);
    const height = width / aspect;
    const cx = base.cx;
    const cy = base.cy;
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
  // Lower-detail z12 frame fill so a tall phone viewport never shows empty
  // background above and below the wide city bbox.
  const WIDE = { x: 2878, y: 1153, w: 12, h: 14, zoom: 12 };
  // Higher-detail z14 patch of central Surgut drawn over the z13 basemap.
  // It is prefetched at build time, so the demo still needs no network tiles.
  const DETAIL = { x: 11524, y: 4632, w: 17, h: 14, zoom: 14 };

  const wide = $derived.by(() => {
    const scale = VIEW_W / view.width;
    const k = 2 ** (ZOOM - WIDE.zoom);
    return {
      x: (WIDE.x * TILE * k - view.minX) * scale,
      y: (WIDE.y * TILE * k - view.minY) * scale,
      width: WIDE.w * TILE * k * scale,
      height: WIDE.h * TILE * k * scale,
    };
  });

  const sprite = $derived.by(() => {
    const scale = VIEW_W / view.width;
    return {
      x: (SPRITE.x * TILE - view.minX) * scale,
      y: (SPRITE.y * TILE - view.minY) * scale,
      width: SPRITE.w * TILE * scale,
      height: SPRITE.h * TILE * scale,
    };
  });

  const detail = $derived.by(() => {
    const scale = VIEW_W / view.width;
    const k = 2 ** (ZOOM - DETAIL.zoom);
    return {
      x: (DETAIL.x * TILE * k - view.minX) * scale,
      y: (DETAIL.y * TILE * k - view.minY) * scale,
      width: DETAIL.w * TILE * k * scale,
      height: DETAIL.h * TILE * k * scale,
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

  function nearestByTime(points: Point[], ts: string): Point | null {
    const target = new Date(ts).getTime();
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
  let hovered = $state<string>('');

  type Tracked = { x: number; y: number; clientX: number; clientY: number };
  type Pinch = {
    distance: number;
    cx: number;
    cy: number;
    scale: number;
    tx: number;
    ty: number;
  };

  let pointers = new Map<number, Tracked>();
  let panStart = { clientX: 0, clientY: 0, tx: 0, ty: 0 };
  let pinchStart: Pinch | null = null;
  let moved = false;
  let pressedVehicle = '';

  onMount(() => {
    const element = container;
    const wheel = (event: WheelEvent): void => onWheel(event);
    element.addEventListener('wheel', wheel, { passive: false });
    return () => element.removeEventListener('wheel', wheel);
  });

  function clampView(): void {
    // A small margin keeps one-finger panning responsive even when the whole
    // city fits the viewport, while the stitched basemap still stays in reach.
    const marginX = VIEW_W * 0.35;
    const marginY = VIEW_H * 0.35;
    const minTx = VIEW_W * (1 - scale) - marginX;
    const minTy = VIEW_H * (1 - scale) - marginY;
    tx = Math.min(marginX, Math.max(minTx, tx));
    ty = Math.min(marginY, Math.max(minTy, ty));
  }

  function resetView(): void {
    scale = 1;
    tx = 0;
    ty = 0;
  }

  function toSvg(event: { clientX: number; clientY: number }): { x: number; y: number } {
    const rect = container.getBoundingClientRect();
    return {
      x: ((event.clientX - rect.left) / rect.width) * VIEW_W,
      y: ((event.clientY - rect.top) / rect.height) * VIEW_H,
    };
  }

  function zoomAt(point: { x: number; y: number }, factor: number): void {
    const next = Math.min(maxScale, Math.max(MIN_SCALE, scale * factor));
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
    if (event.pointerType === 'mouse' && event.button !== 0) {
      return;
    }
    const target = event.target as HTMLElement | null;
    if (target?.closest('button, a')) {
      return;
    }
    pressedVehicle = target?.closest('g[role="button"]')?.getAttribute('aria-label') ?? '';
    if (event.pointerType !== 'mouse') {
      hovered = '';
    }
    container.focus({ preventScroll: true });
    container.setPointerCapture(event.pointerId);
    const point = toSvg(event);
    pointers.set(event.pointerId, {
      x: point.x,
      y: point.y,
      clientX: event.clientX,
      clientY: event.clientY,
    });
    moved = false;
    if (pointers.size === 1) {
      dragging = true;
      pinchStart = null;
      panStart = { clientX: event.clientX, clientY: event.clientY, tx, ty };
    } else if (pointers.size === 2) {
      dragging = false;
      const [a, b] = [...pointers.values()];
      pinchStart = {
        distance: Math.hypot(a.x - b.x, a.y - b.y) || 1,
        cx: (a.x + b.x) / 2,
        cy: (a.y + b.y) / 2,
        scale,
        tx,
        ty,
      };
    }
  }

  function onPointerMove(event: PointerEvent): void {
    const tracked = pointers.get(event.pointerId);
    if (!tracked) {
      return;
    }
    const point = toSvg(event);
    pointers.set(event.pointerId, {
      x: point.x,
      y: point.y,
      clientX: event.clientX,
      clientY: event.clientY,
    });

    if (pointers.size >= 2 && pinchStart) {
      const [a, b] = [...pointers.values()];
      const distance = Math.hypot(a.x - b.x, a.y - b.y) || 1;
      const cx = (a.x + b.x) / 2;
      const cy = (a.y + b.y) / 2;
      const next = Math.min(
        maxScale,
        Math.max(MIN_SCALE, (pinchStart.scale * distance) / pinchStart.distance),
      );
      const k = next / pinchStart.scale;
      tx = cx - k * (pinchStart.cx - pinchStart.tx);
      ty = cy - k * (pinchStart.cy - pinchStart.ty);
      scale = next;
      clampView();
      moved = true;
      return;
    }

    if (!dragging) {
      return;
    }
    const rect = container.getBoundingClientRect();
    const dx = event.clientX - panStart.clientX;
    const dy = event.clientY - panStart.clientY;
    if (Math.abs(dx) + Math.abs(dy) > 4) {
      moved = true;
    }
    tx = panStart.tx + (dx / rect.width) * VIEW_W;
    ty = panStart.ty + (dy / rect.height) * VIEW_H;
    clampView();
  }

  function finishPointer(event: PointerEvent, allowClear: boolean): void {
    if (!pointers.has(event.pointerId)) {
      return;
    }
    pointers.delete(event.pointerId);
    if (container.hasPointerCapture(event.pointerId)) {
      container.releasePointerCapture(event.pointerId);
    }

    if (pointers.size === 1) {
      const [remaining] = [...pointers.values()];
      pinchStart = null;
      dragging = true;
      moved = true;
      panStart = {
        clientX: remaining.clientX,
        clientY: remaining.clientY,
        tx,
        ty,
      };
      return;
    }

    dragging = false;
    pinchStart = null;
    if (pointers.size === 0) {
      if (!moved) {
        if (pressedVehicle !== '') {
          onselect(pressedVehicle);
        } else if (allowClear) {
          onclear();
        }
      }
      pressedVehicle = '';
      moved = false;
    }
  }

  function onKeyDown(event: KeyboardEvent): void {
    const step = (KEY_PAN_PX * unit) / scale;
    switch (event.key) {
      case 'ArrowLeft':
        tx += step;
        break;
      case 'ArrowRight':
        tx -= step;
        break;
      case 'ArrowUp':
        ty += step;
        break;
      case 'ArrowDown':
        ty -= step;
        break;
      case '+':
      case '=':
        zoomAt({ x: VIEW_W / 2, y: VIEW_H / 2 }, 1.4);
        break;
      case '-':
      case '_':
        zoomAt({ x: VIEW_W / 2, y: VIEW_H / 2 }, 1 / 1.4);
        break;
      case '0':
      case 'Home':
        resetView();
        break;
      case 'Escape':
        onclear();
        break;
      default:
        return;
    }
    event.preventDefault();
    clampView();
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

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  bind:this={container}
  bind:clientWidth={frameW}
  bind:clientHeight={frameH}
  class="relative h-[58vh] min-h-[340px] touch-none overflow-hidden overscroll-contain rounded-xl border border-border bg-map-bg select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent sm:h-[var(--map-h)]"
  style={`--map-h:${height}`}
  role="application"
  tabindex="0"
  aria-label={copy.map.ariaLabel}
  aria-describedby="map-keyboard-hint"
  onpointerdown={onPointerDown}
  onpointermove={onPointerMove}
  onpointerup={(event) => finishPointer(event, true)}
  onpointercancel={(event) => finishPointer(event, false)}
  onkeydown={onKeyDown}
  ondblclick={(event) => zoomAt(toSvg(event), 1.6)}
  class:cursor-grabbing={dragging}
  class:cursor-grab={!dragging}
>
  <span id="map-keyboard-hint" class="sr-only">{copy.map.keyboardHint}</span>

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
          {#if frameW < 900}
            <image
              href="/map/surgut-wide.webp"
              x={wide.x}
              y={wide.y}
              width={wide.width}
              height={wide.height}
              preserveAspectRatio="none"
            />
          {/if}
          <image
            href="/map/surgut-network.webp"
            x={sprite.x}
            y={sprite.y}
            width={sprite.width}
            height={sprite.height}
            preserveAspectRatio="none"
          />
          <image
            href="/map/surgut-detail.webp"
            x={detail.x}
            y={detail.y}
            width={detail.width}
            height={detail.height}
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
          {#if !dimmed && (highlightRoute !== '' || scale >= 3)}
            {#each route.stops as stop (stop.id)}
              <circle
                cx={stop.x}
                cy={stop.y}
                r={(3.2 * unit) / scale}
                fill="#ffffff"
                stroke={routeStroke(route.id)}
                stroke-width={(1.4 * unit) / scale}
              />
            {/each}
          {:else if highlightRoute === '' && scale >= 2}
            {#each route.stops as stop (stop.id)}
              <circle
                cx={stop.x}
                cy={stop.y}
                r={(1.5 * unit) / scale}
                fill={routeStroke(route.id)}
                opacity="0.4"
              />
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
            vector-effect="non-scaling-stroke"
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
            onpointerenter={(event) => {
              if (event.pointerType === 'mouse') {
                hovered = bus.vehicle_id;
              }
            }}
            onpointerleave={() => (hovered = '')}
            onkeydown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                onselect(bus.vehicle_id);
              }
            }}
          >
            <circle cx={bus.x} cy={bus.y} r={(14 * unit) / scale} fill="transparent" />
            <circle
              cx={bus.x}
              cy={bus.y}
              r={((bus.vehicle_id === selectedVehicle || bus.vehicle_id === hovered ? 10 : 8) * unit) /
                scale}
              fill={bus.forward ? 'var(--color-route)' : 'var(--color-direction-back)'}
              opacity="0.16"
            />
            <circle
              cx={bus.x}
              cy={bus.y}
              r={((bus.vehicle_id === selectedVehicle ? 6 : 4.5) * unit) / scale}
              fill={bus.forward ? 'var(--color-route)' : 'var(--color-direction-back)'}
              stroke="#ffffff"
              stroke-width={(2 * unit) / scale}
            />
          </g>
        {/each}

        {#each eventMarkers as marker}
          <circle
            cx={marker.x}
            cy={marker.y}
            r={(11 * unit) / scale}
            fill={marker.severity === 'critical'
              ? 'var(--color-danger)'
              : 'var(--color-warning)'}
            opacity="0.12"
          />
          <circle
            cx={marker.x}
            cy={marker.y}
            r={(7 * unit) / scale}
            fill="none"
            stroke={marker.severity === 'critical'
              ? 'var(--color-danger)'
              : 'var(--color-warning)'}
            stroke-width={(2.5 * unit) / scale}
          />
        {/each}
      </g>
    </svg>

    {#if selectedBus}
      <div
        class="absolute top-2 left-2 z-10 flex max-w-[calc(100%-5.5rem)] items-center gap-2 rounded-lg border border-border bg-surface/95 px-2.5 py-1.5 text-xs shadow-sm backdrop-blur"
      >
        <span
          class="h-2 w-2 shrink-0 rounded-full"
          class:bg-route={selectedBus.forward}
          class:bg-direction-back={!selectedBus.forward}
        ></span>
        <span class="truncate font-semibold text-text">{selectedBus.vehicle_id}</span>
        {#if selectedBus.route_id}
          <span class="hidden truncate text-[11px] text-muted sm:inline">{selectedBus.route_id}</span>
        {/if}
        <button
          type="button"
          class="ml-1 grid h-6 w-6 shrink-0 place-items-center rounded-md text-base leading-none text-muted hover:bg-surface-2 hover:text-text"
          aria-label={copy.map.clearSelection}
          title={copy.map.clearSelection}
          onclick={onclear}
        >
          ×
        </button>
      </div>
    {/if}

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
        title={`${copy.map.zoomIn} (+)`}
        class="grid h-10 w-10 place-items-center rounded-lg border border-border bg-surface text-base text-text shadow-sm hover:bg-surface-2 sm:h-8 sm:w-8"
        onclick={() => zoomAt({ x: VIEW_W / 2, y: VIEW_H / 2 }, 1.4)}
      >
        +
      </button>
      <button
        type="button"
        aria-label={copy.map.zoomOut}
        title={`${copy.map.zoomOut} (−)`}
        class="grid h-10 w-10 place-items-center rounded-lg border border-border bg-surface text-base text-text shadow-sm hover:bg-surface-2 sm:h-8 sm:w-8"
        onclick={() => zoomAt({ x: VIEW_W / 2, y: VIEW_H / 2 }, 1 / 1.4)}
      >
        −
      </button>
      <button
        type="button"
        aria-label={copy.map.resetView}
        title={`${copy.map.resetView} (0)`}
        class="grid h-10 w-10 place-items-center rounded-lg border border-border bg-surface text-[11px] text-text shadow-sm hover:bg-surface-2 sm:h-8 sm:w-8"
        onclick={resetView}
      >
        1:1
      </button>
    </div>

    <div
      class="absolute bottom-3 left-3 flex max-w-[calc(100%-1.5rem)] flex-wrap gap-x-2.5 gap-y-0.5 rounded-lg border border-border bg-surface/95 py-1.5 pr-16 pl-2.5 text-[10px] text-muted shadow-sm sm:gap-x-3 sm:gap-y-1 sm:py-2 sm:pr-20 sm:pl-3 sm:text-[11px]"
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
      <span class="hidden w-full text-[10px] leading-snug text-muted/80 sm:block">{copy.map.keyboardHint}</span>
      <span class="w-full text-[10px] leading-snug text-muted/80 sm:hidden">{copy.map.touchHint}</span>
      <a
        class="ml-auto text-[10px] text-muted/80 hover:text-accent"
        href="https://www.openstreetmap.org/copyright"
        target="_blank"
        rel="noopener noreferrer"
      >
        {copy.map.attribution}
      </a>
    </div>
  {/if}
</div>
