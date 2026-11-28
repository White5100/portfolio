// Переключение темы.
//
// Почему не View Transitions: этот механизм снимает полную копию страницы.
// На карте с 38 маршрутами, 100 автобусами и подложкой OSM снимок занимает
// ~250 мс главного потока, поэтому любая анимация поверх него дёргается.
//
// Здесь тема меняется сразу, а цвета плавно перетекают за счёт временного
// класса `theme-switching` (см. app.css). Никаких снимков, кадров и блюра —
// переключение не блокирует интерфейс.

export type Theme = 'light' | 'dark';

const SWITCH_MS = 420;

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
  const root = document.documentElement;
  const next: Theme = readTheme() === 'dark' ? 'light' : 'dark';

  if (matchMedia('(prefers-reduced-motion: reduce)').matches) {
    applyTheme(next);
    return;
  }

  root.classList.add('theme-switching');
  applyTheme(next);
  window.setTimeout(() => root.classList.remove('theme-switching'), SWITCH_MS + 80);
}
