<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { busLabel, copy } from '../lib/i18n';
  import { busesServingStop } from '../lib/stops';
  import type { EventItem, Hotspot, Point, Route } from '../lib/types';

  type Props = {
    routes?: Route[];
    buses?: Point[];
    track?: Point[];
    events?: EventItem[];
    height?: string;
    selectedVehicle?: string;
    onselect?: (vehicleID: string) => void;
    onclear?: () => void;
    onstop?: (stop: { id: string; name: string; lon: number; lat: number; routeID: string }) => void;
    deviationThresholdM?: number;
    highlightRoute?: string;
    deviationToggle?: boolean;
    hotspots?: Hotspot[];
    loading?: boolean;
    eventTracks?: Record<string, Point[]>;
    focus?: MapFocus | null;
  };

  type TrafficLight = { id: string; lat: number; lon: number };
  type HoverStop = { id: string; name: string; x: number; y: number; buses: string[] };
  type MapFocus = { lon: number; lat: number; zoom?: number; key: number; kind?: string };

  let {
    hotspots = [],
    routes = [],
    buses = [],
    track = [],
    events = [],
    height = '520px',
    loading = false,
    eventTracks = {},
    selectedVehicle = '',
    onselect = () => {},
    onclear = () => {},
    onstop = () => {},
    deviationThresholdM = 0,
    highlightRoute = '',
    deviationToggle = false,
    focus = null,
  }: Props = $props();

  const ZOOM = 13;
  const TILE = 256;
  const TILE_COUNT = 2 ** ZOOM;
  const VIEW_W = 1000;
  const MIN_SCALE = 1;
  const MAX_SCALE = 40;
  const KEY_PAN_PX = 90;  let frameW = $state(1000);
  let frameH = $state(600);
  let trafficLights = $state<TrafficLight[]>([]);

  // The basemap is AVIF: a small placeholder is painted first, then the
  // full-size file is fetched in the background and swapped in place.
  const MAP_SRC = {
    network: { low: '/map/surgut-network-low.avif', high: '/map/surgut-network.avif' },
    detail: { low: '/map/surgut-detail-low.avif', high: '/map/surgut-detail.avif' },
  } as const;
  type MapLayer = keyof typeof MAP_SRC;
  let highLayers = $state<Record<MapLayer, boolean>>({
    network: false,
    detail: false,
  });

  function loadHigh(layer: MapLayer): void {
    if (highLayers[layer]) {
      return;
    }
    const image = new Image();
    image.onload = () => {
      highLayers = { ...highLayers, [layer]: true };
    };
    image.src = MAP_SRC[layer].high;
  }

  // Deviations stay hidden until the user asks for them with the map button.
  let showDeviations = $state(false);
  const deviationCount = $derived(events.filter((event) => event.type === 'deviation').length);
  const mapEvents = $derived(
    showDeviations ? events : events.filter((event) => event.type !== 'deviation'),
  );

  const aspect = $derived(frameH > 0 ? frameW / frameH : 5 / 3);
  const VIEW_H = $derived(VIEW_W / aspect);
  // How many SVG units one CSS pixel covers. Marker radii are divided by this
  // and by the current zoom, so dots keep the same screen size at any zoom.
  const unit = $derived(VIEW_W / Math.max(frameW, 1));
  // The desktop viewport is much wider, so the same raster patch runs out of
  // detail sooner. Phones can go deeper before the basemap starts to blur.
  const maxScale = $derived(frameW >= 1024 ? 32 : MAX_SCALE);

  const fallback = { minLon: 73.36, maxLon: 73.43, minLat: 61.235, maxLat: 61.27 };

  function worldX(lon: number): number {
    return ((lon + 180) / 360) * TILE_COUNT * TILE;
  }

  function worldY(lat: number): number {
    const rad = (lat * Math.PI) / 180;
    const mercator = Math.log(Math.tan(rad) + 1 / Math.cos(rad));
    return ((1 - mercator / Math.PI) / 2) * TILE_COUNT * TILE;
  }

  // One z13 snapshot covers the whole demo area, including the phone portrait
  // viewport, so panning never reveals empty borders.
  const SPRITE = { x: 5756, y: 2306, w: 23, h: 23 };
  // Higher-detail z15 patch of central Surgut drawn over the z13 basemap.
  // It is prefetched at build time, so the demo still needs no network tiles.
  const DETAIL = { x: 23059, y: 9268, w: 23, h: 20, zoom: 15 };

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
    // Автобусы не участвуют в границах намеренно: они двигаются каждую
    // секунду, а границы тянут за собой пересчёт всех полилиний маршрутов
    // (тысячи точек) и блокируют главный поток на сотни миллисекунд.
    // Маршрут всегда шире облака автобусов, так что в кадр они попадают.
    if (coords.length === 0) {
      return null;
    }
    let minX = Number.POSITIVE_INFINITY;
    let maxX = Number.NEGATIVE_INFINITY;
    let minY = Number.POSITIVE_INFINITY;
    let maxY = Number.NEGATIVE_INFINITY;
    let count = 0;
    const spriteMinX = SPRITE.x * TILE;
    const spriteMaxX = (SPRITE.x + SPRITE.w) * TILE;
    const spriteMinY = SPRITE.y * TILE;
    const spriteMaxY = (SPRITE.y + SPRITE.h) * TILE;
    for (const [lon, lat] of coords) {
      const x = worldX(lon);
      const y = worldY(lat);
      // Загруженные в базу маршруты из другого города не должны раздвигать
      // карту Сургута до состояния «весь регион и видны края подложки».
      if (x < spriteMinX || x > spriteMaxX || y < spriteMinY || y > spriteMaxY) {
        continue;
      }
      minX = Math.min(minX, x);
      maxX = Math.max(maxX, x);
      minY = Math.min(minY, y);
      maxY = Math.max(maxY, y);
      count += 1;
    }
    if (count === 0) {
      return null;
    }
    return {
      minX,
      maxX,
      minY,
      maxY,
      cx: (minX + maxX) / 2,
      cy: (minY + maxY) / 2,
    };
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
    const wantedW = Math.max(base.maxX - base.minX, 1) * 1.18;
    const wantedH = Math.max(base.maxY - base.minY, 1) * 1.18;
    let width = Math.max(wantedW, wantedH * aspect);
    let height = width / aspect;
    const spriteW = SPRITE.w * TILE;
    const spriteH = SPRITE.h * TILE;
    if (width > spriteW) {
      width = spriteW;
      height = width / aspect;
    }
    if (height > spriteH) {
      height = spriteH;
      width = height * aspect;
    }
    const spriteMinX = SPRITE.x * TILE;
    const spriteMinY = SPRITE.y * TILE;
    const cx = Math.max(
      spriteMinX + width / 2,
      Math.min(spriteMinX + spriteW - width / 2, base.cx),
    );
    const cy = Math.max(
      spriteMinY + height / 2,
      Math.min(spriteMinY + spriteH - height / 2, base.cy),
    );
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

  // Геометрия используется для отрисовки, а не для расчётов: прореживаем её до
  // ~120 точек на маршрут. Детализация на экране сохраняется, а число узлов
  // SVG падает в разы — от этого зависит и отклик опроса, и стоимость снимка
  // страницы при смене темы.
  // Без упрощения: исходная геометрия уже следует дорогам, и любая
  // фильтрация срезает повороты и уводит линию во дворы.
  const ROUTE_TOLERANCE = 0;

  type Vec2 = { x: number; y: number };

  function segmentDistanceSq(point: Vec2, a: Vec2, b: Vec2): number {
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const length = dx * dx + dy * dy;
    if (length === 0) {
      return (point.x - a.x) ** 2 + (point.y - a.y) ** 2;
    }
    const t = Math.max(0, Math.min(1, ((point.x - a.x) * dx + (point.y - a.y) * dy) / length));
    const px = a.x + t * dx;
    const py = a.y + t * dy;
    return (point.x - px) ** 2 + (point.y - py) ** 2;
  }

  function simplifyPath(points: Vec2[], tolerance: number): Vec2[] {
    if (points.length <= 2) {
      return points;
    }
    const keep = new Uint8Array(points.length);
    keep[0] = 1;
    keep[points.length - 1] = 1;
    const limit = tolerance * tolerance;
    const stack: Array<[number, number]> = [[0, points.length - 1]];
    while (stack.length > 0) {
      const [first, last] = stack.pop() as [number, number];
      let farthest = -1;
      let farthestDistance = limit;
      for (let index = first + 1; index < last; index += 1) {
        const distance = segmentDistanceSq(points[index], points[first], points[last]);
        if (distance > farthestDistance) {
          farthest = index;
          farthestDistance = distance;
        }
      }
      if (farthest !== -1) {
        keep[farthest] = 1;
        stack.push([first, farthest], [farthest, last]);
      }
    }
    return points.filter((_, index) => keep[index] === 1);
  }

  const hotspotLines = $derived(
    (hotspots ?? []).flatMap((spot) => {
      const route = routes.find((item) => item.id === spot.route_id);
      if (!route) {
        return [];
      }
      const from = route.stops.find((stop) => stop.seq === spot.from_seq);
      const to = route.stops.find((stop) => stop.seq === spot.to_seq);
      if (!from || !to) {
        return [];
      }
      return [
        {
          id: `${spot.route_id}-${spot.from_seq}-${spot.to_seq}`,
          from: project(from.lon, from.lat),
          to: project(to.lon, to.lat),
          spot,
        },
      ];
    }),
  );

  const routePaths = $derived(
    routes.map((route) => {
      const projected = route.geometry.map(([lon, lat]) => project(lon, lat));
      const points = simplifyPath(projected, ROUTE_TOLERANCE);
      return {
        id: route.id,
        name: route.name,
        points,
        stops: route.stops.map((stop) => ({ ...stop, ...project(stop.lon, stop.lat) })),
      };
    }),
  );

  const trackPath = $derived(track.map((point) => project(point.lon, point.lat)));

  function textValue(value: unknown): string {
    return typeof value === 'string' ? value : '';
  }

  const incidentSegments = $derived.by(() => {
    const result: Array<{
      key: string;
      points: Array<{ x: number; y: number }>;
      color: string;
      label: string;
      kind: string;
      vehicleID: string;
      distanceM: number;
      x: number;
      y: number;
    }> = [];
    for (const event of mapEvents) {
      if (event.type !== 'deviation' && event.type !== 'accident' && event.type !== 'congestion') {
        continue;
      }
      if (event.type === 'deviation' && !showDeviations) {
        continue;
      }
      const segment = event.segment;
      const bus = buses.find((item) => item.vehicle_id === event.vehicle_id);
      const routeId =
        textValue(segment?.route_id) ||
        bus?.route_id ||
        (routes.length === 1 ? routes[0].id : '');
      const route = routes.find((item) => item.id === routeId);
      if (!route || route.geometry.length < 2) {
        continue;
      }
      // Координата события важнее старого segment_index: после перепрокладки
      // маршрута индексы сдвинулись, а широта/долгота осталась прежней.
      let index: number;
      const lon = Number(segment?.lon);
      const lat = Number(segment?.lat);
      if (Number.isFinite(lon) && Number.isFinite(lat)) {
        index = closestOnRoute(route, lon, lat).index;
      } else if (Number.isFinite(Number(segment?.segment_index))) {
        index = Number(segment?.segment_index);
      } else if (bus) {
        index = closestOnRoute(route, bus.lon, bus.lat).index;
      } else {
        continue;
      }
      index = Math.max(0, Math.min(route.geometry.length - 2, Math.round(index)));
      let points: Array<{ x: number; y: number }> = [];
      if (event.type === 'deviation') {
        const track = eventTracks[event.vehicle_id] ?? [];
        const from = new Date(event.start_ts).getTime() - 30_000;
        const to = new Date(event.end_ts).getTime() + 30_000;
        const slice = track
          .filter((point) => {
            const ts = new Date(point.ts).getTime();
            return !point.outlier && ts >= from && ts <= to;
          })
          .map((point) => project(point.lon, point.lat));
        if (slice.length >= 2) {
          points = slice;
        }
      }
      if (points.length < 2) {
        const start = Math.max(0, index - 2);
        const end = Math.min(route.geometry.length - 1, index + 3);
        points = route.geometry.slice(start, end + 1).map(([lon, lat]) => project(lon, lat));
      }
      if (points.length < 2) {
        continue;
      }
      const middle = points[Math.floor(points.length / 2)];
      const kind =
        event.type === 'accident'
          ? copy.map.incidentAccident
          : event.type === 'congestion'
            ? copy.map.incidentCongestion
            : copy.map.deviation;
      result.push({
        key: `${event.type}-${event.vehicle_id}-${event.start_ts}`,
        points,
        color: eventColor(event),
        label: `№${event.vehicle_id.replace(/^bus-/, '')} · ${kind}`,
        kind,
        vehicleID: event.vehicle_id,
        distanceM: event.max_distance_m ?? 0,
        x: middle.x,
        y: middle.y,
      });
    }
    return result;
  });

  function smoothPath(points: Array<{ x: number; y: number }>): string {
    if (points.length < 3) {
      return points.map((point, index) => `${index === 0 ? 'M' : 'L'} ${point.x} ${point.y}`).join(' ');
    }
    let d = `M ${points[0].x} ${points[0].y}`;
    for (let index = 1; index < points.length - 1; index += 1) {
      const point = points[index];
      const next = points[index + 1];
      d += ` Q ${point.x} ${point.y} ${(point.x + next.x) / 2} ${(point.y + next.y) / 2}`;
    }
    const last = points[points.length - 1];
    return `${d} L ${last.x} ${last.y}`;
  }

  const lightMarkers = $derived(
    trafficLights.map((light) => ({ ...light, ...project(light.lon, light.lat) })),
  );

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

  function closestOnRoute(route: Route, lon: number, lat: number): { lon: number; lat: number; distanceM: number; index: number } {
    let best = { lon, lat, distanceM: Number.POSITIVE_INFINITY, index: 0 };
    const cos = Math.cos((lat * Math.PI) / 180);
    for (let i = 1; i < route.geometry.length; i += 1) {
      const a = route.geometry[i - 1];
      const b = route.geometry[i];
      const dx = (b[0] - a[0]) * cos;
      const dy = b[1] - a[1];
      const px = (lon - a[0]) * cos;
      const py = lat - a[1];
      const length = dx * dx + dy * dy;
      const t = length === 0 ? 0 : Math.max(0, Math.min(1, (px * dx + py * dy) / length));
      const closestLon = a[0] + (b[0] - a[0]) * t;
      const closestLat = a[1] + (b[1] - a[1]) * t;
      const distance = Math.hypot((closestLon - lon) * cos, closestLat - lat) * 111320;
      if (distance < best.distanceM) {
        best = { lon: closestLon, lat: closestLat, distanceM: distance, index: i - 1 };
      }
    }
    return best;
  }

  function eventColor(event: EventItem): string {
    if (event.type === 'accident' || event.type === 'deviation') {
      return 'var(--color-danger)';
    }
    if (event.type === 'congestion') {
      return 'var(--color-warning)';
    }
    return event.severity === 'critical' ? 'var(--color-danger)' : 'var(--color-warning)';
  }

  const trackOff = $derived(
    deviationThresholdM > 0 && routes.length > 0
      ? track.map((point) => distanceToRoutes(point.lon, point.lat) > deviationThresholdM)
      : [],
  );
  const busMarkers = $derived(
    buses.map((bus) => {
      const route = routes.find((item) => item.id === bus.route_id);
      const snap =
        route && route.geometry.length > 1 ? closestOnRoute(route, bus.lon, bus.lat) : null;
      const threshold = deviationThresholdM > 0 ? deviationThresholdM : 50;
      const outlier = bus.outlier === true;
      const offRoute = !outlier && snap !== null && snap.distanceM > threshold;
      // On-route GPS noise is snapped to the line, so the dot and its route
      // visually agree. A real deviation stays at its actual position and is red.
      const snapped = snap !== null && (outlier || !offRoute);
      const actual = project(bus.lon, bus.lat);
      const onRoute = snap ? project(snap.lon, snap.lat) : null;
      const display = snapped && onRoute ? onRoute : actual;
      return {
        ...bus,
        x: display.x,
        y: display.y,
        rawX: actual.x,
        rawY: actual.y,
        routeX: onRoute?.x ?? null,
        routeY: onRoute?.y ?? null,
        routeIndex: snap?.index ?? -1,
        distanceM: snap?.distanceM ?? 0,
        offRoute,
        outlier,
        forward: isForward(bus),
      };
    }),
  );

  type BusMarker = (typeof busMarkers)[number];

  // Автобусы едут между обновлениями состояния, а не телепортируются.
  // CSS-transition на SVG-transform в части браузеров не запускается, поэтому
  // позицию ведём сами через requestAnimationFrame: это одинаково работает и
  // в Chrome, и там, где анимации SVG отключены настройками ОС.
  let animatedMarkers = $state<BusMarker[]>([]);
  let motionFrame = 0;

  $effect(() => {
    const targets = busMarkers;
    if (targets.length === 0) {
      animatedMarkers = [];
      return;
    }
    const previous = untrack(() => animatedMarkers);
    const from = new Map(previous.map((bus) => [bus.vehicle_id, bus]));
    const startedAt = performance.now();
    const duration = 900;
    cancelAnimationFrame(motionFrame);
    const step = (timestamp: number): void => {
      const progress = Math.min(1, (timestamp - startedAt) / duration);
      const eased = 1 - (1 - progress) ** 3;
      animatedMarkers = targets.map((bus) => {
        const start = from.get(bus.vehicle_id);
        if (!start) {
          return bus;
        }
        // Перемотка времени — это не движение автобуса. Большой скачок
        // фиксируем сразу, иначе точка «летит» через весь город.
        if (Math.hypot(bus.x - start.x, bus.y - start.y) > 80) {
          return bus;
        }
        return {
          ...bus,
          x: start.x + (bus.x - start.x) * eased,
          y: start.y + (bus.y - start.y) * eased,
        };
      });
      if (progress < 1) {
        motionFrame = requestAnimationFrame(step);
      }
    };
    motionFrame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(motionFrame);
  });

  // A map-only toggle: keep the whole fleet in view or leave just the selected
  // vehicle. It appears only while a bus is selected and never filters the
  // picker above the map.
  let solo = $state(false);
  let soloOwner = $state('');

  const soloActive = $derived(solo && selectedVehicle !== '' && soloOwner === selectedVehicle);
  const shownBusMarkers = $derived.by(() => {
    const markers = animatedMarkers.length > 0 ? animatedMarkers : busMarkers;
    if (!soloActive) {
      return markers;
    }
    const selected = markers.find((bus) => bus.vehicle_id === selectedVehicle);
    if (!selected || selected.route_id === '') {
      return markers.filter((bus) => bus.vehicle_id === selectedVehicle);
    }
    // Keep every bus of the selected route, not one dot.
    return markers.filter((bus) => bus.route_id === selected.route_id);
  });

  function toggleSolo(): void {
    solo = !soloActive;
    soloOwner = selectedVehicle;
  }

  $effect(() => {
    if (selectedVehicle === '') {
      solo = false;
      soloOwner = '';
    }
  });

  const eventMarkers = $derived(
    mapEvents.flatMap((event) => {
      const segment = event.segment;
      const segmentLon = Number(segment?.lon);
      const segmentLat = Number(segment?.lat);
      const hasSegmentPoint = Number.isFinite(segmentLon) && Number.isFinite(segmentLat);
      const bus =
        buses.find((item) => item.vehicle_id === event.vehicle_id) ??
        nearestByTime(track, event.start_ts);
      if (!hasSegmentPoint && !bus) {
        return [];
      }
      const lon = hasSegmentPoint ? segmentLon : (bus as Point).lon;
      const lat = hasSegmentPoint ? segmentLat : (bus as Point).lat;
      return [{ ...event, ...project(lon, lat), color: eventColor(event) }];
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

  // При смене зума карта прыгает целиком. Незавершённая интерполяция в этот
  // момент выглядит как «летающие» точки, поэтому сразу фиксируем автобусы
  // на текущих позициях и начинаем движение заново уже в новом масштабе.
  let isFullscreen = $state(false);

  async function toggleFullscreen(): Promise<void> {
    try {
      if (document.fullscreenElement === container) {
        await document.exitFullscreen();
      } else if (container.requestFullscreen) {
        await container.requestFullscreen();
      }
    } catch {
      // Fullscreen может быть запрещён политикой браузера — карта остаётся как есть.
    }
  }

  let lastScale = 0;
  $effect(() => {
    const nextScale = scale;
    if (nextScale === lastScale) {
      return;
    }
    lastScale = nextScale;
    cancelAnimationFrame(motionFrame);
    animatedMarkers = untrack(() => busMarkers);
  });

  let tx = $state(0);
  let ty = $state(0);
  let dragging = $state(false);
  let container: HTMLDivElement;
  let hovered = $state<string>('');
  let hoveredStop = $state<HoverStop | null>(null);
  let hoveredSegment = $state('');
  const hoveredIncident = $derived(
    incidentSegments.find((segment) => segment.key === hoveredSegment) ?? null,
  );

  function showStop(stop: { id: string; name: string; lon: number; lat: number; x: number; y: number }): void {
    hoveredStop = {
      id: stop.id,
      name: stop.name,
      x: stop.x,
      y: stop.y,
      buses: busesServingStop(routes, buses, stop).map((bus) => bus.vehicle_id),
    };
  }

  // Markers grow with the zoom level (0% far away, +15% at the closest zoom)
  // while the road polylines keep their width.
  const objectGrow = $derived(
    1 + (0.15 * Math.log2(Math.max(scale, 1))) / Math.log2(Math.max(maxScale, 2)),
  );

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
    const syncFullscreen = (): void => {
      isFullscreen = document.fullscreenElement === element;
    };
    element.addEventListener('wheel', wheel, { passive: false });
    document.addEventListener('fullscreenchange', syncFullscreen);
    void fetch('/data/traffic-lights.json')
      .then((response) => (response.ok ? response.json() : []))
      .then((data: unknown) => {
        if (Array.isArray(data)) {
          trafficLights = data.filter(
            (item): item is TrafficLight =>
              typeof item === 'object' &&
              item !== null &&
              typeof (item as TrafficLight).lat === 'number' &&
              typeof (item as TrafficLight).lon === 'number',
          );
        }
      })
      .catch(() => {
        trafficLights = [];
      });
    return () => {
      element.removeEventListener('wheel', wheel);
      document.removeEventListener('fullscreenchange', syncFullscreen);
    };
  });

  function clampView(): void {
    // Stop at the edges of the stitched basemap instead of revealing the page
    // background. When the image is smaller than the viewport, center it.
    const left = sprite.x * scale;
    const top = sprite.y * scale;
    const right = (sprite.x + sprite.width) * scale;
    const bottom = (sprite.y + sprite.height) * scale;
    if (right - left >= VIEW_W) {
      tx = Math.min(-left, Math.max(VIEW_W - right, tx));
    } else {
      tx = (VIEW_W - (right - left)) / 2 - left;
    }
    if (bottom - top >= VIEW_H) {
      ty = Math.min(-top, Math.max(VIEW_H - bottom, ty));
    } else {
      ty = (VIEW_H - (bottom - top)) / 2 - top;
    }
  }

  let focusFrame = 0;
  let focusTimer: ReturnType<typeof setTimeout> | null = null;
  let focusToken = 0;

  function focusMap(lon: number, lat: number, zoom: number): void {
    focusToken += 1;
    const token = focusToken;
    const point = project(lon, lat);
    const start = { scale, tx, ty };
    const targetScale = Math.min(maxScale, Math.max(scale, zoom));
    scale = targetScale;
    tx = VIEW_W / 2 - point.x * targetScale;
    ty = VIEW_H / 2 - point.y * targetScale;
    clampView();
    const end = { scale, tx, ty };
    scale = start.scale;
    tx = start.tx;
    ty = start.ty;
    cancelAnimationFrame(focusFrame);
    const startedAt = performance.now();
    const step = (timestamp: number): void => {
      const progress = Math.min(1, (timestamp - startedAt) / 360);
      const eased = 1 - (1 - progress) ** 3;
      scale = start.scale + (end.scale - start.scale) * eased;
      tx = start.tx + (end.tx - start.tx) * eased;
      ty = start.ty + (end.ty - start.ty) * eased;
      if (progress < 1) {
        focusFrame = requestAnimationFrame(step);
      }
    };
    focusFrame = requestAnimationFrame(step);
    if (focusTimer) {
      window.clearTimeout(focusTimer);
    }
    // Если вкладка не в фокусе, браузер может не вызывать rAF. Через 0.5 с
    // всё равно доводим камеру до цели, чтобы клик по событию не терялся.
    focusTimer = window.setTimeout(() => {
      if (token === focusToken) {
        scale = end.scale;
        tx = end.tx;
        ty = end.ty;
      }
    }, 500);
  }

  $effect(() => {
    const target = focus;
    if (!target) {
      return;
    }
    if (target.kind === 'deviation') {
      showDeviations = true;
    }
    untrack(() => focusMap(target.lon, target.lat, target.zoom ?? 12));
    return () => {
      cancelAnimationFrame(focusFrame);
      if (focusTimer) {
        window.clearTimeout(focusTimer);
      }
    };
  });

  function resetView(): void {
    scale = 1;
    tx = 0;
    ty = 0;
    clampView();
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
    pressedVehicle = target?.closest('g[role="button"]')?.getAttribute('data-vehicle-id') ?? '';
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

  const selectedBus = $derived(
    (animatedMarkers.length > 0 ? animatedMarkers : busMarkers).find(
      (bus) => bus.vehicle_id === selectedVehicle,
    ) ?? null,
  );
  const selectedBackward = $derived(selectedBus ? !selectedBus.forward : false);
  const hoveredBus = $derived(
    (animatedMarkers.length > 0 ? animatedMarkers : busMarkers).find(
      (bus) => bus.vehicle_id === hovered,
    ) ?? null,
  );
  const directionColor = $derived(
    selectedBackward ? 'var(--color-map-comet-back)' : 'var(--color-map-comet)',
  );

  type Vec = { x: number; y: number };
  type PathOnRoute = { points: Vec[]; lengths: number[]; total: number };

  const selectedColor = $derived(
    selectedBus
      ? selectedBus.offRoute && showDeviations
        ? 'var(--color-danger)'
        : selectedBus.outlier
          ? 'var(--color-warning)'
          : directionColor
      : directionColor,
  );

  // Direction arrows are drawn only for the selected bus: a short comet that
  // grows out of the bus, stretches into an arrow along its travel direction,
  // then pulls its tail forward and vanishes at the tip.
  const cometPath = $derived.by<PathOnRoute | null>(() => {
    const bus = selectedBus;
    if (!bus || !bus.route_id || bus.routeIndex < 0) {
      return null;
    }
    const route = routes.find((item) => item.id === bus.route_id);
    if (!route || route.geometry.length < 2) {
      return null;
    }
    const geometry = route.geometry.map(([lon, lat]) => project(lon, lat));
    const start: Vec =
      bus.routeX !== null && bus.routeY !== null
        ? { x: bus.routeX, y: bus.routeY }
        : { x: bus.x, y: bus.y };
    const points: Vec[] = [start];
    if (bus.forward) {
      for (let i = bus.routeIndex + 1; i < geometry.length; i += 1) {
        points.push(geometry[i]);
      }
    } else {
      for (let i = bus.routeIndex; i >= 0; i -= 1) {
        points.push(geometry[i]);
      }
    }
    const lengths = [0];
    for (let i = 1; i < points.length; i += 1) {
      const dx = points[i].x - points[i - 1].x;
      const dy = points[i].y - points[i - 1].y;
      lengths.push(lengths[i - 1] + Math.hypot(dx, dy));
    }
    const total = lengths[lengths.length - 1] ?? 0;
    if (total < 1) {
      return null;
    }
    return { points, lengths, total };
  });

  function pointOnPath(path: PathOnRoute, distance: number): Vec & { angle: number } {
    const target = Math.max(0, Math.min(distance, path.total));
    let index = 1;
    while (index < path.points.length - 1 && (path.lengths[index] ?? 0) < target) {
      index += 1;
    }
    const a = path.points[index - 1];
    const b = path.points[index];
    const segment = (path.lengths[index] ?? 0) - (path.lengths[index - 1] ?? 0);
    const along = (target - (path.lengths[index - 1] ?? 0)) / (segment || 1);
    return {
      x: a.x + (b.x - a.x) * along,
      y: a.y + (b.y - a.y) * along,
      angle: (Math.atan2(b.y - a.y, b.x - a.x) * 180) / Math.PI,
    };
  }

  function slicePath(path: PathOnRoute, from: number, to: number): Vec[] {
    const points: Vec[] = [pointOnPath(path, from)];
    for (let i = 1; i < path.points.length; i += 1) {
      const distance = path.lengths[i] ?? 0;
      if (distance > from && distance < to) {
        points.push(path.points[i]);
      }
    }
    points.push(pointOnPath(path, to));
    return points;
  }

  function easeOutCubic(t: number): number {
    return 1 - (1 - t) ** 3;
  }

  function easeInCubic(t: number): number {
    return t ** 3;
  }

  const COMET_CYCLE_MS = 2400;
  let cometPhase = $state(0);

  $effect(() => {
    if (selectedVehicle === '') {
      cometPhase = 0;
      return;
    }
    let frame = requestAnimationFrame(function step(now: number): void {
      cometPhase = (now % COMET_CYCLE_MS) / COMET_CYCLE_MS;
      frame = requestAnimationFrame(step);
    });
    return () => cancelAnimationFrame(frame);
  });

  const comet = $derived.by(() => {
    const path = cometPath;
    if (!path) {
      return null;
    }
    const maxLength = Math.min(path.total, (150 * objectGrow * unit) / scale);
    let from = 0;
    let to = 0;
    if (cometPhase < 0.45) {
      to = maxLength * easeOutCubic(cometPhase / 0.45);
    } else if (cometPhase < 0.58) {
      to = maxLength;
    } else if (cometPhase < 0.95) {
      to = maxLength;
      from = maxLength * easeInCubic((cometPhase - 0.58) / 0.37);
    } else {
      return null;
    }
    if (to - from < 0.2) {
      return { points: [] as Vec[], head: pointOnPath(path, to), dot: true };
    }
    return { points: slicePath(path, from, to), head: pointOnPath(path, to), dot: false };
  });

  const selectedPath = $derived(
    highlightRoute !== '' ? (routePaths.find((route) => route.id === highlightRoute) ?? null) : null,
  );
  const routeArrows = $derived.by(() => {
    const path = selectedPath;
    if (!path || path.points.length < 2) {
      return [];
    }
    const color = selectedBackward
      ? 'var(--color-map-comet)'
      : 'var(--color-map-route-back)';
    const spacing = Math.max(28, (105 * unit) / scale);
    const arrows: Array<{ x: number; y: number; angle: number; color: string }> = [];
    let nextAt = spacing / 2;
    let travelled = 0;
    for (let index = 1; index < path.points.length && arrows.length < 90; index += 1) {
      const from = path.points[index - 1];
      const to = path.points[index];
      const dx = to.x - from.x;
      const dy = to.y - from.y;
      const length = Math.hypot(dx, dy);
      if (length < 1) {
        continue;
      }
      while (nextAt <= travelled + length && arrows.length < 90) {
        const t = (nextAt - travelled) / length;
        arrows.push({
          x: from.x + dx * t,
          y: from.y + dy * t,
          angle: (Math.atan2(dy, dx) * 180) / Math.PI,
          color,
        });
        nextAt += spacing;
      }
      travelled += length;
    }
    return arrows;
  });

  function routeStroke(routeId: string): string {
    if (highlightRoute !== '' && routeId === highlightRoute && selectedBackward) {
      return 'var(--color-map-route-back)';
    }
    return 'var(--color-map-route)';
  }

  const hoveredPos = $derived(
    hoveredBus
      ? {
          left: ((hoveredBus.x * scale + tx) / VIEW_W) * frameW,
          top: ((hoveredBus.y * scale + ty) / VIEW_H) * frameH,
        }
      : null,
  );

  const hoveredStopPos = $derived(
    hoveredStop
      ? {
          left: ((hoveredStop.x * scale + tx) / VIEW_W) * frameW,
          top: ((hoveredStop.y * scale + ty) / VIEW_H) * frameH,
        }
      : null,
  );

  const hoveredIncidentPos = $derived(
    hoveredIncident
      ? {
          left: ((hoveredIncident.x * scale + tx) / VIEW_W) * frameW,
          top: ((hoveredIncident.y * scale + ty) / VIEW_H) * frameH,
        }
      : null,
  );
</script>

<div class="space-y-2">
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  bind:this={container}
  bind:clientWidth={frameW}
  bind:clientHeight={frameH}
  class="map-frame relative h-[46vh] min-h-[300px] touch-none overflow-hidden overscroll-contain rounded-xl border border-border bg-map-bg select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent sm:h-[var(--map-h)]"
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
    <div class="flex h-full items-center justify-center p-4 text-center text-sm text-muted"><span class="rounded-lg bg-surface/85 px-3 py-2">
      {loading ? copy.common.loading : copy.common.empty}
    </span></div>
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
        <g class="map-basemap">
          <image
            href={highLayers.network ? MAP_SRC.network.high : MAP_SRC.network.low}
            x={sprite.x}
            y={sprite.y}
            width={sprite.width}
            height={sprite.height}
            preserveAspectRatio="none"
            onload={() => loadHigh('network')}
          />
          {#if scale >= 1}
            <image
              class="map-detail"
              href={highLayers.detail ? MAP_SRC.detail.high : MAP_SRC.detail.low}
              x={detail.x}
              y={detail.y}
              width={detail.width}
              height={detail.height}
              preserveAspectRatio="none"
              onload={() => loadHigh('detail')}
            />
          {/if}
        </g>

        {#each routePaths as route (route.id)}
          {@const dimmed = highlightRoute !== '' && route.id !== highlightRoute}
          <polyline
            points={route.points.map((point) => `${point.x},${point.y}`).join(' ')}
            fill="none"
            stroke="var(--color-map-line-casing)"
            stroke-width={dimmed ? 6 : 10}
            stroke-linecap="round"
            stroke-linejoin="round"
            opacity={dimmed ? 0.25 : 0.85}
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
              <g
                role="button"
                tabindex="0"
                class="outline-none"
                aria-label={`${copy.map.stop}: ${stop.name || stop.id}`}
                onpointerdown={(event) => event.stopPropagation()}
                onpointerenter={(event) => {
                  if (event.pointerType === 'mouse') {
                    showStop(stop);
                  }
                }}
                onpointerleave={() => (hoveredStop = null)}
                onclick={(event) => {
                  event.stopPropagation();
                  onstop({ id: stop.id, name: stop.name, lon: stop.lon, lat: stop.lat, routeID: route.id });
                }}
                onkeydown={(event) => {
                  if (event.key === 'Enter' || event.key === ' ') {
                    event.preventDefault();
                    onstop({ id: stop.id, name: stop.name, lon: stop.lon, lat: stop.lat, routeID: route.id });
                  }
                }}
              >
                <circle
                  cx={stop.x}
                  cy={stop.y}
                  r={(7 * objectGrow * unit) / scale}
                  fill="transparent"
                />
                <circle
                  cx={stop.x}
                  cy={stop.y}
                  r={(3.2 * objectGrow * unit) / scale}
                  fill="var(--color-surface)"
                  stroke={routeStroke(route.id)}
                  stroke-width={(1.4 * objectGrow * unit) / scale}
                />
              </g>
            {/each}
          {:else if highlightRoute === '' && scale >= 2}
            {#each route.stops as stop (stop.id)}
              <g
                role="button"
                tabindex="0"
                class="outline-none"
                aria-label={`${copy.map.stop}: ${stop.name || stop.id}`}
                onpointerdown={(event) => event.stopPropagation()}
                onpointerenter={(event) => {
                  if (event.pointerType === 'mouse') {
                    showStop(stop);
                  }
                }}
                onpointerleave={() => (hoveredStop = null)}
                onclick={(event) => {
                  event.stopPropagation();
                  onstop({ id: stop.id, name: stop.name, lon: stop.lon, lat: stop.lat, routeID: route.id });
                }}
                onkeydown={(event) => {
                  if (event.key === 'Enter' || event.key === ' ') {
                    event.preventDefault();
                    onstop({ id: stop.id, name: stop.name, lon: stop.lon, lat: stop.lat, routeID: route.id });
                  }
                }}
              >
                <circle
                  cx={stop.x}
                  cy={stop.y}
                  r={(6 * objectGrow * unit) / scale}
                  fill="transparent"
                />
                <circle
                  cx={stop.x}
                  cy={stop.y}
                  r={(1.5 * objectGrow * unit) / scale}
                  fill={routeStroke(route.id)}
                  opacity="0.4"
                />
              </g>
            {/each}
          {/if}
        {/each}

        {#if selectedPath}
          <polyline
            points={selectedPath.points.map((point) => `${point.x},${point.y}`).join(' ')}
            fill="none"
            stroke={selectedBackward ? 'var(--color-map-comet)' : 'var(--color-map-route-back)'}
            stroke-width="2.2"
            stroke-dasharray="3 15"
            stroke-linecap="round"
            stroke-linejoin="round"
            opacity="0.8"
            vector-effect="non-scaling-stroke"
            pointer-events="none"
            class="route-flow"
          />
          {#each routeArrows as arrow, index (index)}
            <g
              transform={`translate(${arrow.x} ${arrow.y}) rotate(${arrow.angle}) scale(${unit / scale})`}
              class="route-arrow"
              style={`animation-delay:${index * 70}ms`}
              pointer-events="none"
            >
              <path
                d="M 6 0 L -3 3.6 L -3 -3.6 Z"
                fill={arrow.color}
                stroke="var(--color-surface)"
                stroke-width="1"
                stroke-linejoin="round"
              />
            </g>
          {/each}
        {/if}

        {#each incidentSegments as segment (segment.key)}
          <path
            d={smoothPath(segment.points)}
            fill="none"
            stroke={segment.color}
            stroke-width="16"
            stroke-linecap="round"
            stroke-linejoin="round"
            opacity="0.16"
            vector-effect="non-scaling-stroke"
            pointer-events="none"
          />
          <path
            d={smoothPath(segment.points)}
            fill="none"
            stroke="var(--color-surface)"
            stroke-width="11"
            stroke-linecap="round"
            stroke-linejoin="round"
            opacity="0.95"
            vector-effect="non-scaling-stroke"
            pointer-events="none"
          />
          <polyline
            points={segment.points.map((point) => `${point.x},${point.y}`).join(' ')}
            fill="none"
            stroke="transparent"
            stroke-width="24"
            stroke-linecap="round"
            stroke-linejoin="round"
            class="cursor-pointer outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
            role="button"
            tabindex="0"
            aria-label={`${busLabel(segment.vehicleID)}: ${segment.kind}`}
            pointer-events="stroke"
            onpointerenter={(event) => {
              if (event.pointerType === 'mouse') {
                hoveredSegment = segment.key;
              }
            }}
            onpointerleave={() => (hoveredSegment = '')}
            onclick={() => onselect(segment.vehicleID)}
            onkeydown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                onselect(segment.vehicleID);
              }
            }}
          />
          <path
            d={smoothPath(segment.points)}
            fill="none"
            stroke={segment.color}
            stroke-width={hoveredSegment === segment.key ? 9 : 6}
            stroke-linecap="round"
            stroke-linejoin="round"
            vector-effect="non-scaling-stroke"
            pointer-events="none"
          />
        {/each}

        {#each lightMarkers as light (light.id)}
          {#if scale >= 8}
            <g
              transform={`translate(${light.x} ${light.y}) scale(${(unit / scale) * objectGrow})`}
              pointer-events="none"
            >
              <rect
                x="-3.5"
                y="-6"
                width="7"
                height="12"
                rx="2"
                fill="var(--color-map-signal)"
                stroke="var(--color-surface)"
                stroke-width="1"
              />
              <circle cx="0" cy="-3.6" r="1.4" fill="var(--color-danger)" />
              <circle cx="0" cy="0" r="1.4" fill="var(--color-warning)" />
              <circle cx="0" cy="3.6" r="1.4" fill="var(--color-success)" />
            </g>
          {:else if scale >= 4}
            <circle
              cx={light.x}
              cy={light.y}
              r={(2 * objectGrow * unit) / scale}
              fill="var(--color-map-signal)"
              stroke="var(--color-surface)"
              stroke-width={(0.8 * objectGrow * unit) / scale}
              pointer-events="none"
            />
          {/if}
        {/each}

        {#if trackPath.length > 1}
          <polyline
            points={trackPath.map((point) => `${point.x},${point.y}`).join(' ')}
            fill="none"
            stroke="var(--color-surface)"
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
          {#if showDeviations && index > 0 && (trackOff[index - 1] || trackOff[index])}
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

        {#if comet}
          {#if comet.dot}
            <circle
              cx={comet.head.x}
              cy={comet.head.y}
              r={(4 * objectGrow * unit) / scale}
              fill={selectedColor}
              stroke="var(--color-surface)"
              stroke-width={(1.2 * objectGrow * unit) / scale}
              pointer-events="none"
            />
          {:else if comet.points.length > 1}
            <polyline
              points={comet.points.map((point) => `${point.x},${point.y}`).join(' ')}
              fill="none"
              stroke={selectedColor}
              stroke-width={(4 * objectGrow * unit) / scale}
              stroke-linecap="round"
              stroke-linejoin="round"
              opacity="0.95"
              pointer-events="none"
            />
            <g
              transform={`translate(${comet.head.x} ${comet.head.y}) rotate(${comet.head.angle}) scale(${(objectGrow * unit) / scale})`}
              pointer-events="none"
            >
              <path
                d="M 10 0 L -5 -6 L -5 6 Z"
                fill={selectedColor}
                stroke="var(--color-surface)"
                stroke-width="1.3"
                stroke-linejoin="round"
              />
            </g>
          {/if}
        {/if}

        {#if showDeviations}
          {#each hotspotLines as line (line.id)}
            <line
              x1={line.from.x}
              y1={line.from.y}
              x2={line.to.x}
              y2={line.to.y}
              stroke={line.spot.critical > 0 ? 'var(--color-danger)' : 'var(--color-warning)'}
              stroke-width={10 + Math.min(line.spot.count, 6) * 2.5}
              stroke-linecap="round"
              opacity="0.6"
              vector-effect="non-scaling-stroke"
              pointer-events="none"
            />
          {/each}
        {/if}

        {#each shownBusMarkers as bus (bus.vehicle_id)}
          {@const color =
            bus.offRoute && showDeviations
              ? 'var(--color-danger)'
              : bus.outlier
                ? 'var(--color-warning)'
                : bus.forward
                  ? 'var(--color-map-route)'
                  : 'var(--color-map-route-back)'}
          {@const arrowColor =
            bus.offRoute && showDeviations
              ? 'var(--color-danger)'
              : bus.outlier
                ? 'var(--color-warning)'
                : bus.forward
                  ? 'var(--color-map-comet)'
                  : 'var(--color-map-route-back)'}
          {@const marker = (unit * objectGrow) / scale}
          <g
            role="button"
            tabindex="0"
            data-vehicle-id={bus.vehicle_id}
            aria-label={bus.offRoute ? `${bus.vehicle_id} — ${copy.map.deviation}` : bus.vehicle_id}
            class="bus-marker cursor-pointer outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
            style={`transform: translate(${bus.x}px, ${bus.y}px)`}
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
            <circle r={16 * marker} fill="transparent" />
            <g transform={`rotate(${bus.course})`} pointer-events="none">
              <path
                d={`M 0 ${-20 * marker} C ${4 * marker} ${-15 * marker}, ${5.5 * marker} ${-11 * marker}, ${5.5 * marker} ${-8 * marker} A ${5.5 * marker} ${5.5 * marker} 0 1 1 ${-5.5 * marker} ${-8 * marker} C ${-5.5 * marker} ${-11 * marker}, ${-4 * marker} ${-15 * marker}, 0 ${-20 * marker} Z`}
                fill={arrowColor}
                stroke="var(--color-surface)"
                stroke-width={1.1 * marker}
                stroke-linejoin="round"
              />
            </g>
            <circle
              r={(bus.vehicle_id === selectedVehicle ? 8.2 : bus.vehicle_id === hovered ? 7.6 : 7) *
                marker}
              fill={color}
              stroke="var(--color-surface)"
              stroke-width={1.6 * marker}
            />
            {#if bus.vehicle_id === selectedVehicle}
              <circle
                r={10.6 * marker}
                fill="none"
                stroke="var(--color-surface)"
                stroke-width={1.2 * marker}
                opacity="0.9"
              />
            {/if}
            {#if hoveredIncident?.vehicleID === bus.vehicle_id}
              <circle
                r={15 * marker}
                fill="none"
                stroke={color}
                stroke-width={2.2 * marker}
                opacity="0.95"
              />
            {/if}
          </g>
        {/each}

        {#each eventMarkers as marker}
          <circle
            cx={marker.x}
            cy={marker.y}
            r={(11 * objectGrow * unit) / scale}
            fill={marker.color}
            opacity="0.12"
            pointer-events="none"
          />
          <circle
            cx={marker.x}
            cy={marker.y}
            r={(7 * objectGrow * unit) / scale}
            fill="none"
            stroke={marker.color}
            stroke-width={(2.5 * objectGrow * unit) / scale}
            pointer-events="none"
          />
        {/each}

        {#each incidentSegments as segment (segment.key)}
            {@const labelWidth = (segment.label.length * 6 + 16) * ((objectGrow * unit) / scale)}
            <g
              transform={`translate(${segment.x} ${segment.y - (13 * objectGrow * unit) / scale})`}
              class="cursor-pointer outline-none"
              role="button"
              tabindex="0"
              aria-label={`${busLabel(segment.vehicleID)}: ${segment.kind}`}
              onpointerenter={(event) => {
                if (event.pointerType === 'mouse') {
                  hoveredSegment = segment.key;
                }
              }}
              onpointerleave={() => (hoveredSegment = '')}
              onclick={() => onselect(segment.vehicleID)}
              onkeydown={(event) => {
                if (event.key === 'Enter' || event.key === ' ') {
                  event.preventDefault();
                  onselect(segment.vehicleID);
                }
              }}
            >
              <rect
                x={-labelWidth / 2}
                y={(-8 * objectGrow * unit) / scale}
                width={labelWidth}
                height={(16 * objectGrow * unit) / scale}
                rx={(4 * objectGrow * unit) / scale}
                fill="var(--color-surface)"
                stroke={segment.color}
                stroke-width={(0.9 * objectGrow * unit) / scale}
              />
              <text
                x="0"
                y="0"
                text-anchor="middle"
                dominant-baseline="middle"
                font-size={(10 * objectGrow * unit) / scale}
                fill={segment.color}
              >
                {segment.label}
              </text>
            </g>
        {/each}
      </g>
    </svg>

    {#if selectedBus}
      <div
        class="absolute top-2 left-2 z-10 flex max-w-[calc(100%-11rem)] items-center gap-2 rounded-lg border border-border bg-surface/95 px-2.5 py-1.5 text-xs shadow-sm backdrop-blur"
      >
        <span
          class="h-2 w-2 shrink-0 rounded-full"
          class:bg-danger={selectedBus.offRoute && showDeviations}
          class:bg-warning={selectedBus.outlier}
          class:bg-map-route={(!selectedBus.offRoute || !showDeviations) && !selectedBus.outlier && selectedBus.forward}
          class:bg-map-route-back={(!selectedBus.offRoute || !showDeviations) && !selectedBus.outlier && !selectedBus.forward}
        ></span>
        <span class="truncate font-semibold text-text">{busLabel(selectedBus.vehicle_id)}</span>
        {#if selectedBus.route_id}
          <span class="hidden truncate text-[11px] text-muted sm:inline">
            {(routes.find((r) => r.id === selectedBus?.route_id)?.name ?? selectedBus.route_id)?.replace(/^Маршрут\s*/, '')}
          </span>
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

    <div class="absolute top-2 right-2 z-10 flex flex-col items-end gap-1.5">
      <button
        type="button"
        class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-surface/95 text-text shadow-sm backdrop-blur transition hover:bg-surface-2"
        aria-label={isFullscreen ? copy.map.exitFullscreen : copy.map.fullscreen}
        title={isFullscreen ? copy.map.exitFullscreen : copy.map.fullscreen}
        onclick={() => void toggleFullscreen()}
      >
        {#if isFullscreen}
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        {:else}
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        {/if}
      </button>
      {#if selectedVehicle !== ''}
        <button
          type="button"
          class="rounded-lg border border-border bg-surface/95 px-2.5 py-1.5 text-xs font-medium whitespace-nowrap text-text shadow-sm backdrop-blur transition hover:bg-surface-2"
          aria-pressed={soloActive}
          title={soloActive ? copy.map.showAllBuses : copy.map.onlyRoute}
          onclick={toggleSolo}
        >
          {soloActive ? copy.map.showAllBuses : copy.map.onlyRoute}
        </button>
      {/if}
      {#if deviationToggle}
        <button
          type="button"
          class="rounded-lg border border-border bg-surface/95 px-2.5 py-1.5 text-xs font-medium text-text shadow-sm backdrop-blur transition hover:bg-surface-2 aria-pressed:border-danger/60 aria-pressed:bg-danger/10 aria-pressed:text-danger"
          aria-pressed={showDeviations}
          title={copy.map.deviationsHint}
          onclick={() => {
            showDeviations = !showDeviations;
          }}
        >
          {copy.map.deviations}{deviationCount > 0 ? ` · ${deviationCount}` : ''}
        </button>
      {/if}
    </div>

    {#if hoveredBus && hoveredPos}
      <div
        class="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-[125%] rounded-lg border border-border bg-surface px-2.5 py-1.5 text-xs shadow-lg"
        style={`left:${hoveredPos.left}px; top:${hoveredPos.top}px`}
      >
        <div class="font-semibold text-text">{busLabel(hoveredBus.vehicle_id)}</div>
        <div class="text-[11px] text-muted">
          {Math.round(hoveredBus.speed_kmh)} {copy.common.kmh}
          {#if hoveredBus.route_id}
            · {routes.find((r) => r.id === hoveredBus?.route_id)?.name ?? hoveredBus.route_id}
          {/if}
        </div>
      </div>
    {/if}

    {#if hoveredIncident && hoveredIncidentPos}
      <div
        class="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-[125%] rounded-lg border border-border bg-surface px-3 py-2 text-xs shadow-lg"
        style={`left:${hoveredIncidentPos.left}px; top:${hoveredIncidentPos.top}px`}
      >
        <div class="font-semibold text-text">
          {busLabel(hoveredIncident.vehicleID)}
        </div>
        <div class="text-[11px] text-muted">
          {hoveredIncident.kind}
          {#if hoveredIncident.distanceM > 0}
            · {Math.round(hoveredIncident.distanceM)} {copy.common.meters}
          {/if}
        </div>
        <div class="mt-1 text-[10px] text-muted">{copy.map.incidentClickHint}</div>
      </div>
    {/if}

    {#if hoveredStop && hoveredStopPos}
      <div
        class="pointer-events-none absolute z-10 w-56 -translate-x-1/2 -translate-y-[125%] rounded-lg border border-border bg-surface px-3 py-2 text-xs shadow-lg"
        style={`left:${hoveredStopPos.left}px; top:${hoveredStopPos.top}px`}
      >
        <div class="font-semibold text-text">{hoveredStop.name}</div>
        <div class="mt-1 text-[11px] text-muted">{copy.map.stopBuses}</div>
        {#if hoveredStop.buses.length > 0}
          <div class="mt-1 flex flex-wrap gap-1">
            {#each hoveredStop.buses.slice(0, 4) as vehicle}
              <span class="rounded border border-border bg-surface-2 px-1.5 py-0.5 text-[10px] font-medium text-text tabular-nums">
                №{vehicle.replace(/^bus-/, '')}
              </span>
            {/each}
            {#if hoveredStop.buses.length > 4}
              <span class="text-[10px] text-muted">
                {copy.map.moreBuses.replace('{n}', String(hoveredStop.buses.length - 4))}
              </span>
            {/if}
          </div>
        {:else}
          <div class="mt-1 text-[11px] text-muted">{copy.map.noStopBuses}</div>
        {/if}
        <div class="mt-1 text-[10px] text-muted">{copy.map.stopClickHint}</div>
      </div>
    {/if}
  {/if}
</div>

{#if routes.length > 0 || track.length > 0}
  <div
    class="flex flex-wrap gap-x-2.5 gap-y-0.5 rounded-lg border border-border bg-surface px-2.5 py-1.5 text-[10px] text-muted sm:gap-x-3 sm:gap-y-1 sm:px-3 sm:py-2 sm:text-[11px]"
  >
    <span class="flex items-center gap-1.5">
      <span class="h-1 w-4 rounded-full bg-map-route"></span>{copy.map.planned}
    </span>
    <span class="flex items-center gap-1.5">
      <span class="h-0.5 w-4 border-t-2 border-dashed border-track"></span>{copy.map.track}
    </span>
    <span class="flex items-center gap-1.5">
      <span class="h-2 w-2 rounded-full border-2 border-route bg-surface"></span>{copy.map.stop}
    </span>
    {#if showDeviations && hotspotLines.length > 0}
      <span class="flex items-center gap-1.5">
        <span class="h-1 w-4 rounded-full bg-danger/40"></span>{copy.map.hotspot}
      </span>
    {/if}
    <span class="flex items-center gap-1.5">
      <span class="h-2 w-2 rounded-full bg-map-route"></span>{copy.map.forward}
    </span>
    <span class="flex items-center gap-1.5">
      <span class="h-2 w-2 rounded-full bg-map-route-back"></span>{copy.map.backward}
    </span>
    <span class="flex items-center gap-1.5">
      <svg viewBox="0 0 10 14" class="h-3 w-2.5" aria-hidden="true">
        <rect
          x="1"
          y="0.5"
          width="8"
          height="13"
          rx="2"
          fill="var(--color-map-signal)"
          stroke="var(--color-muted)"
          stroke-width="0.6"
        />
        <circle cx="5" cy="4" r="1.3" fill="var(--color-danger)" />
        <circle cx="5" cy="7" r="1.3" fill="var(--color-warning)" />
        <circle cx="5" cy="10" r="1.3" fill="var(--color-success)" />
      </svg>
      {copy.map.trafficLight}
    </span>
    {#if deviationThresholdM > 0 && showDeviations}
      <span class="flex items-center gap-1.5">
        <span class="h-1 w-4 rounded-full bg-danger"></span>{copy.map.deviationSegment}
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
