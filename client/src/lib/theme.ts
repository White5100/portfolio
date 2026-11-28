// Переключение темы: волнистый фронт идёт со всех четырёх краёв к центру.
//
// Волна идёт по снимку интерфейса (View Transitions), поэтому контур специально
// простой — 18 вершин и 10 кадров: браузер успевает пересчитывать его каждый
// кадр. Масштаба и блюра нет, после перехода страница остаётся резкой.
//
// Снимок страницы на карте с 38 маршрутами стоит ~200 мс, поэтому первый кадр
// перехода может подтормозить. Если это мешает — следующий шаг в облегчении
// карты (canvas вместо SVG), а не в упрощении контура.

import { markBusy } from './ui-busy';

export type Theme = 'light' | 'dark';

type ViewTransitionDoc = Document & {
  startViewTransition?: (callback: () => void) => { ready: Promise<void> };
};

export function readTheme(): Theme {
  return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
}

export function applyTheme(theme: Theme): void {
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem('rp-theme', theme);
  } catch (error) {
    void error;
  }
}

function waveFrames(): Keyframe[] {
  const cx = window.innerWidth / 2;
  const cy = window.innerHeight / 2;
  const startRadius = Math.hypot(cx, cy) * 1.2;
  const steps = 10;
  const vertices = 18;
  const waves = 3;
  const frames: Keyframe[] = [];

  for (let step = 0; step <= steps; step += 1) {
    const progress = step / steps;
    const radius = startRadius * (1 - progress);
    const amplitude = 0.03 + 0.09 * progress;
    const points: string[] = [];

    for (let index = 0; index < vertices; index += 1) {
      const angle = (index / vertices) * Math.PI * 2;
      const r = radius * (1 + amplitude * Math.sin(angle * waves));
      points.push(
        `${(cx + Math.cos(angle) * r).toFixed(0)}px ${(cy + Math.sin(angle) * r).toFixed(0)}px`,
      );
    }

    frames.push({ clipPath: `polygon(${points.join(', ')})` });
  }

  return frames;
}

export function toggleTheme(): void {
  const next: Theme = readTheme() === 'dark' ? 'light' : 'dark';
  const doc = document as ViewTransitionDoc;

  if (!doc.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    applyTheme(next);
    return;
  }

  // Пока идёт переход, живая карта не обновляется: её тик занимает ~250 мс и
  // попадает ровно в середину волны.
  markBusy(900);

  const transition = doc.startViewTransition(() => applyTheme(next));
  void transition.ready.then(() => {
    document.documentElement.animate(waveFrames(), {
      duration: 450,
      easing: 'linear',
      fill: 'both',
      pseudoElement: '::view-transition-old(root)',
    });
  });
}
