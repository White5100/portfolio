<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import { copy } from '../lib/i18n';
  import type { Health } from '../lib/types';

  let health = $state<Health | null>(null);
  let mode = $state<'loading' | 'live' | 'demo'>('loading');

  onMount(() => {
    // Health is useful but not needed for the first paint: run it after the
    // initial render so it does not sit on the LCP critical path.
    const timer = setTimeout(() => {
      void loadHealth();
    }, 0);
    return () => clearTimeout(timer);
  });

  async function loadHealth(): Promise<void> {
    try {
      const result = await api.health();
      health = result;
      mode = result.status === 'ok' ? 'live' : 'demo';
    } catch {
      mode = 'demo';
    }
  }


  type Theme = 'light' | 'dark';
  let theme = $state<Theme>('light');

  onMount(() => {
    const stored = localStorage.getItem('rp-theme');
    const initial: Theme = stored === 'dark' ? 'dark' : 'light';
    theme = initial;
    document.documentElement.dataset.theme = initial;
  });

  // Переключение темы волной из точки клика (View Transitions API).
  function toggleTheme(event: MouseEvent): void {
    const next: Theme = theme === 'dark' ? 'light' : 'dark';
    const apply = (): void => {
      theme = next;
      document.documentElement.dataset.theme = next;
      localStorage.setItem('rp-theme', next);
    };

    const doc = document as Document & {
      startViewTransition?: (callback: () => void) => { ready: Promise<void> };
    };
    if (!doc.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
      apply();
      return;
    }

    const transition = doc.startViewTransition(apply);
    const x = event.clientX;
    const y = event.clientY;
    const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y)) * 1.05;

    // Звезда-вихрь: зубчатый многоугольник растёт и закручивается от точки
    // клика, а старый кадр уходит в лёгкий блюр и уменьшение.
    const spikes = 9;
    const inner = 0.78;
    const steps = 16;
    const clipAt = (progress: number): string => {
      const r = radius * progress;
      const spin = -0.85 * progress;
      const points: string[] = [];
      for (let i = 0; i < spikes * 2; i += 1) {
        const angle = spin + (i / (spikes * 2)) * Math.PI * 2;
        const length = (i % 2 === 0 ? 1 : inner) * r;
        points.push(
          `${(x + Math.cos(angle) * length).toFixed(1)}px ${(y + Math.sin(angle) * length).toFixed(1)}px`,
        );
      }
      return `polygon(${points.join(', ')})`;
    };
    const frames = Array.from({ length: steps + 1 }, (_, index) => ({
      clipPath: clipAt(index / steps),
    }));

    void transition.ready.then(() => {
      document.documentElement.animate(frames, {
        duration: 820,
        easing: 'cubic-bezier(.22, .61, .36, 1)',
        pseudoElement: '::view-transition-new(root)',
      });
      document.documentElement.animate(
        [
          { transform: 'scale(1)', filter: 'blur(0px)' },
          { transform: 'scale(0.982)', filter: 'blur(7px)' },
        ],
        {
          duration: 820,
          easing: 'cubic-bezier(.4, 0, .2, 1)',
          pseudoElement: '::view-transition-old(root)',
        },
      );
    });
  }

  const modeLabel = $derived(
    mode === 'live' ? copy.common.apiOk : mode === 'loading' ? '…' : copy.common.demoMode,
  );
  const modeClass = $derived(
    mode === 'live'
      ? 'border-success/30 bg-success/10 text-success'
      : 'border-warning/30 bg-warning/10 text-warning',
  );
</script>

<header class="sticky top-0 z-40 border-b border-border bg-surface/95 backdrop-blur">
  <div class="mx-auto flex w-full max-w-[1600px] items-center justify-between gap-4 px-3 py-2.5 lg:px-6">
    <a href="#/" class="flex min-w-0 items-center gap-3">
      <span class="grid h-9 w-9 shrink-0 place-items-center rounded-lg bg-accent text-white">
        <svg viewBox="0 0 24 24" class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M4 18c4.5 0 4-12 8-12s3.5 12 8 12" stroke-linecap="round" />
          <circle cx="4" cy="18" r="2" fill="currentColor" stroke="none" />
          <circle cx="20" cy="18" r="2" fill="currentColor" stroke="none" />
        </svg>
      </span>
      <span class="min-w-0">
        <span class="block truncate text-[15px] leading-tight font-semibold tracking-tight">
          {copy.appName}
        </span>
        <span class="hidden truncate text-[11px] text-muted sm:block">{copy.tagline}</span>
      </span>
    </a>

    <div class="flex shrink-0 items-center gap-2">
      <button
        type="button"
        class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-surface-2 text-muted transition hover:text-text"
        aria-label={theme === 'dark' ? copy.common.themeLight : copy.common.themeDark}
        title={theme === 'dark' ? copy.common.themeLight : copy.common.themeDark}
        onclick={toggleTheme}
      >
        {#if theme === 'dark'}
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5L19 19M19 5l-1.5 1.5M6.5 17.5L5 19" stroke-linecap="round" />
          </svg>
        {:else}
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" stroke-linejoin="round" />
          </svg>
        {/if}
      </button>
      <span class={`inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-[11px] ${modeClass}`}>
        <span class="h-1.5 w-1.5 rounded-full bg-current"></span>
        {modeLabel}
      </span>
    </div>
  </div>
</header>
