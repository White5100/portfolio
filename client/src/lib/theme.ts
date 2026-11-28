// Переключение темы без снимков страницы.
//
// View Transitions снимают копию экрана (~150–200 мс на этой карте) — именно
// этот снимок и давал рывок. Здесь снимка нет вообще:
//
// 1. тема меняется сразу, синхронно;
// 2. поверх накладывается полупрозрачная вуаль цвета прежней темы;
// 3. у вуали анимируется clip-path: волнистый фронт идёт со всех краёв к центру
//    и гаснет.
//
// Вуаль — один простой слой, поэтому пересчёт контура дешёвый, а страница под
// ней не перерисовывается. На время эффекта живая карта не опрашивается.

import { markBusy } from './ui-busy';

export type Theme = 'light' | 'dark';

const DURATION_MS = 460;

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
  const root = document.documentElement;

  if (matchMedia('(prefers-reduced-motion: reduce)').matches) {
    applyTheme(next);
    return;
  }

  const oldBackground = getComputedStyle(root).getPropertyValue('--color-bg').trim();

  // Сначала вуаль, потом тема: перекрас страницы происходит под уже наложенным
  // слоем, а не посреди анимации.
  const veil = document.createElement('div');
  veil.setAttribute('aria-hidden', 'true');
  veil.style.cssText = [
    'position:fixed',
    'inset:0',
    'z-index:2147483000',
    'pointer-events:none',
    'opacity:0.45',
    `background:${oldBackground || '#ffffff'}`,
  ].join(';');
  document.body.appendChild(veil);

  markBusy(DURATION_MS + 250);
  applyTheme(next);

  const wave = veil.animate(waveFrames(), {
    duration: DURATION_MS,
    easing: 'linear',
    fill: 'both',
  });
  const fade = veil.animate([{ opacity: 0.45 }, { opacity: 0.45 }, { opacity: 0 }], {
    duration: DURATION_MS,
    easing: 'linear',
    fill: 'both',
  });

  Promise.all([wave.finished, fade.finished])
    .catch(() => undefined)
    .finally(() => veil.remove());
}
