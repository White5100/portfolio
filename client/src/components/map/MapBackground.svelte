<script lang="ts">
  import type { MapRect } from '../../lib/map-types';

  type Props = {
    frameW: number;
    scale: number;
    wide: MapRect;
    sprite: MapRect;
    detail: MapRect;
  };

  let { frameW, scale, wide, sprite, detail }: Props = $props();
</script>

<g class="map-basemap">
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
  {#if scale >= 1.5}
    <image
      href="/map/surgut-detail.webp"
      x={detail.x}
      y={detail.y}
      width={detail.width}
      height={detail.height}
      preserveAspectRatio="none"
    />
  {/if}
</g>
