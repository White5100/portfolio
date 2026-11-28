// Переключение темы: экран схлопывается с краёв в точку по центру, а новая
// тема проявляется из-под него без блюра.
//
// View Transitions снимают «до» и «после». Старый слой кладём сверху (см.
// app.css), ужимаем его к центру и скругляем углы — он «сворачивается» в точку.
// Новый слой не анимируем вовсе: он появляется сразу резким, поэтому после
// перехода на странице не остаётся ни blur, ни filter.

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
    // Сжатие в точку: масштаб уходит почти в ноль, углы скругляются, к концу
    // слой растворяется. Блюра нет ни в одном кадре.
    document.documentElement.animate(
      [
        { offset: 0, transform: 'scale(1)', borderRadius: '0px', opacity: 1 },
        { offset: 0.35, transform: 'scale(0.82)', borderRadius: '8%', opacity: 0.98 },
        { offset: 0.7, transform: 'scale(0.44)', borderRadius: '26%', opacity: 0.8 },
        { offset: 0.9, transform: 'scale(0.14)', borderRadius: '44%', opacity: 0.4 },
        { offset: 1, transform: 'scale(0.02)', borderRadius: '50%', opacity: 0 },
      ],
      {
        duration: 820,
        easing: 'cubic-bezier(.45, 0, .55, 1)',
        fill: 'both',
        pseudoElement: '::view-transition-old(root)',
      },
    );
  });
}
