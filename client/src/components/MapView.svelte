<script lang="ts">
  import { copy } from '../lib/i18n';
  import type { EventItem, Point, Route } from '../lib/types';

  type Props = {
    routes?: Route[];
    buses?: Point[];
    track?: Point[];
    events?: EventItem[];
    height?: string;
  };

  let { routes = [], buses = [], track = [], events = [], height = '520px' }: Props = $props();

  const ZOOM = 14;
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

  // Fit the data into a 1000x600 view, then expand the shorter side so the
  // OSM tiles always fill the whole frame.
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

  const tileImages = $derived.by(() => {
    const firstX = Math.floor(view.minX / TILE);
    const lastX = Math.floor((view.minX + view.width) / TILE);
    const firstY = Math.floor(view.minY / TILE);
    const lastY = Math.floor((view.minY + view.height) / TILE);
    const scale = VIEW_W / view.width;
    const size = TILE * scale;
    const tiles: { key: string; href: string; x: number; y: number; size: number }[] = [];
    for (let x = firstX; x <= lastX; x += 1) {
      for (let y = firstY; y <= lastY; y += 1) {
        tiles.push({
          key: `${x}/${y}`,
          href: `/map/tiles/${ZOOM}/${x}/${y}.png`,
          x: (x * TILE - view.minX) * scale,
          y: (y * TILE - view.minY) * scale,
          size,
        });
      }
    }
    return tiles;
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
  const busMarkers = $derived(buses.map((bus) => ({ ...bus, ...project(bus.lon, bus.lat) })));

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
</script>

<div
  bind:clientWidth={frameW}
  bind:clientHeight={frameH}
  class="relative h-[340px] overflow-hidden rounded-xl border border-border bg-map-bg sm:h-[var(--map-h)]"
  style={`--map-h:${height}`}
>
  {#if routes.length === 0 && track.length === 0}
    <div class="flex h-full items-center justify-center text-sm text-muted">
      {copy.common.empty}
    </div>
  {:else}
    <svg
      viewBox={`0 0 ${VIEW_W} ${VIEW_H}`}
      preserveAspectRatio="xMidYMid slice"
      class="h-full w-full"
      role="img"
      aria-label={copy.map.ariaLabel}
    >
      <rect width={VIEW_W} height={VIEW_H} fill="var(--color-map-bg)" />

      <g style="filter:saturate(0.4) contrast(0.96) brightness(1.03)">
        {#each tileImages as tile (tile.key)}
          <image
            href={tile.href}
            x={tile.x}
            y={tile.y}
            width={tile.size}
            height={tile.size}
            preserveAspectRatio="none"
          />
        {/each}
      </g>

      {#each routePaths as route (route.id)}
        <polyline
          points={route.points.map((point) => `${point.x},${point.y}`).join(' ')}
          fill="none"
          stroke="#ffffff"
          stroke-width="10"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <polyline
          points={route.points.map((point) => `${point.x},${point.y}`).join(' ')}
          fill="none"
          stroke="var(--color-route)"
          stroke-width="5"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        {#each route.stops as stop (stop.id)}
          <circle
            cx={stop.x}
            cy={stop.y}
            r="6.5"
            fill="#ffffff"
            stroke="var(--color-route)"
            stroke-width="3"
          />
        {/each}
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
        />
      {/if}

      {#each busMarkers as bus (bus.vehicle_id)}
        <circle
          cx={bus.x}
          cy={bus.y}
          r="9"
          fill="var(--color-accent)"
          opacity="0.16"
        />
        <circle
          cx={bus.x}
          cy={bus.y}
          r="5"
          fill="var(--color-accent)"
          stroke="#ffffff"
          stroke-width="2"
        />
      {/each}

      {#each eventMarkers as marker}
        <circle
          cx={marker.x}
          cy={marker.y}
          r="13"
          fill={marker.severity === 'critical' ? 'var(--color-danger)' : 'var(--color-warning)'}
          opacity="0.12"
        />
        <circle
          cx={marker.x}
          cy={marker.y}
          r="8"
          fill="none"
          stroke={marker.severity === 'critical'
            ? 'var(--color-danger)'
            : 'var(--color-warning)'}
          stroke-width="3"
        />
      {/each}
    </svg>

    <div
      class="absolute bottom-3 left-3 flex max-w-[calc(100%-1.5rem)] flex-wrap gap-x-3 gap-y-1 rounded-xl border border-border bg-surface/95 px-3 py-2 text-[11px] text-muted shadow-sm"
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
        <span class="h-2 w-2 rounded-full bg-accent"></span>{copy.map.bus}
      </span>
    </div>

    <a
      class="absolute right-2 bottom-2 rounded bg-surface/90 px-1.5 py-0.5 text-[10px] text-muted hover:text-accent"
      href="https://www.openstreetmap.org/copyright"
      target="_blank"
      rel="noopener noreferrer"
    >
      {copy.map.attribution}    </a>
  {/if}
</div>
