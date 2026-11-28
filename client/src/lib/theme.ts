// Переключение темы: волнистый фронт идёт со всех четырёх краёв к центру и
// сходится в точку, открывая новую тему.
//
// Клип старого слоя — замкнутый многоугольник вокруг центра с синусоидальной
// кромкой. Радиус уменьшается до нуля, амплитуда волны растёт к центру, фаза
// чуть проворачивается. Масштаба и блюра нет ни в одном кадре, поэтому после
// перехода на странице не остаётся ни filter, ни остаточного размытия.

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
  // Стартовый радиус должен перекрывать углы экрана.
  const startRadius = Math.hypot(cx, cy) * 1.2;
  const steps = 24;
  const vertices = 72;
  const waves = 6;
  const frames: Keyframe[] = [];

  for (let step = 0; step <= steps; step += 1) {
    const progress = step / steps;
    const radius = startRadius * (1 - progress) ** 1.15;
    // К центру волна становится заметнее, а фронт слегка проворачивается.
    const amplitude = 0.022 + 0.075 * progress;
    const phase = -0.9 * progress;
    const points: string[] = [];

    for (let index = 0; index < vertices; index += 1) {
      const angle = (index / vertices) * Math.PI * 2;
      const r = radius * (1 + amplitude * Math.sin(angle * waves + phase));
      points.push(
        `${(cx + Math.cos(angle) * r).toFixed(1)}px ${(cy + Math.sin(angle) * r).toFixed(1)}px`,
      );
    }

    frames.push({ clipPath: `polygon(${points.join(', ')})` });
  }

  return frames;
}

export function toggleTheme(): void {
  const next: Theme = readTheme() === 'dark' ? 'light' : 'dark';
  const apply = (): void => applyTheme(next);
  const doc = document as ViewTransitionDoc;

  if (!doc.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    apply();
    return;
  }

  const transition = doc.startViewTransition(apply);
  void transition.ready.then(() => {
    document.documentElement.animate(waveFrames(), {
      duration: 900,
      easing: 'linear',
      fill: 'both',
      pseudoElement: '::view-transition-old(root)',
    });
  });
}
