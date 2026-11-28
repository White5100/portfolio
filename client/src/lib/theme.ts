// Переключение темы с разными переходами.
//
// Все варианты используют View Transitions API: браузер снимает «до» и «после»,
// а мы анимируем псевдоэлементы. Геометрия у вариантов разная, поэтому переходы
// читаются по-разному: растворение, жалюзи, косая шторка, вспышка с зумом.

export type Theme = 'light' | 'dark';
export type ThemeAnim = 'dissolve' | 'blinds' | 'wipe' | 'zoom';

export const themeAnims: ThemeAnim[] = ['dissolve', 'blinds', 'wipe', 'zoom'];

export const themeAnimLabels: Record<ThemeAnim, string> = {
  dissolve: 'Растворение',
  blinds: 'Жалюзи',
  wipe: 'Шторка со скосом',
  zoom: 'Вспышка с зумом',
};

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

function isAnim(value: string | null): value is ThemeAnim {
  return value !== null && (themeAnims as string[]).includes(value);
}

export function readAnim(): ThemeAnim {
  const fromUrl = new URLSearchParams(location.search).get('anim');
  if (isAnim(fromUrl)) {
    return fromUrl;
  }
  try {
    const stored = localStorage.getItem('rp-anim');
    if (isAnim(stored)) {
      return stored;
    }
  } catch (error) {
    void error;
  }
  return 'dissolve';
}

export function saveAnim(anim: ThemeAnim): void {
  try {
    localStorage.setItem('rp-anim', anim);
  } catch (error) {
    void error;
  }
}

function runDreamyTransition(): void {
  document.documentElement.animate(
    {
      opacity: ['0', '1'],
      filter: ['blur(26px)', 'blur(0px)'],
      transform: ['scale(1.035)', 'scale(1)'],
    },
    {
      duration: 900,
      easing: 'cubic-bezier(.22,.61,.36,1)',
      pseudoElement: '::view-transition-new(root)',
    },
  );
  document.documentElement.animate(
    { opacity: ['1', '0'], filter: ['blur(0px)', 'blur(12px)'] },
    { duration: 900, easing: 'ease-in-out', pseudoElement: '::view-transition-old(root)' },
  );
}

function runBlinds(): void {
  // Диагональные полосы: ширина растёт, пока полосы не сольются в сплошное.
  const frames: Keyframe[] = [];
  for (let i = 0; i <= 12; i += 1) {
    const width = (i / 12) * 90;
    const mask = `repeating-linear-gradient(105deg, #000 0 ${width}px, transparent ${width}px ${width * 2 + 1}px)`;
    frames.push({ maskImage: mask, webkitMaskImage: mask } as Keyframe);
  }
  document.documentElement.animate(frames, {
    duration: 900,
    easing: 'ease-in-out',
    pseudoElement: '::view-transition-new(root)',
  });
  document.documentElement.animate(
    { opacity: ['1', '0.35'] },
    { duration: 900, easing: 'ease-in-out', pseudoElement: '::view-transition-old(root)' },
  );
}

function runSkewWipe(): void {
  // Косая граница проходит слева направо.
  const skew = 28;
  const frames: Keyframe[] = [];
  for (let i = 0; i <= 14; i += 1) {
    const edge = -skew + (i / 14) * (100 + skew * 2);
    frames.push({ clipPath: `polygon(0 0, ${edge}% 0, ${edge - skew}% 100%, 0 100%)` });
  }
  document.documentElement.animate(frames, {
    duration: 850,
    easing: 'cubic-bezier(.65,0,.35,1)',
    pseudoElement: '::view-transition-new(root)',
  });
  document.documentElement.animate(
    { filter: ['blur(0px)', 'blur(5px)'] },
    { duration: 850, easing: 'ease-in-out', pseudoElement: '::view-transition-old(root)' },
  );
}

function runZoomFlash(): void {
  document.documentElement.animate(
    {
      opacity: ['0', '1'],
      transform: ['scale(0.9)', 'scale(1)'],
      filter: ['brightness(1.9) blur(10px)', 'brightness(1) blur(0px)'],
    },
    {
      duration: 780,
      easing: 'cubic-bezier(.16,1,.3,1)',
      pseudoElement: '::view-transition-new(root)',
    },
  );
  document.documentElement.animate(
    { transform: ['scale(1)', 'scale(1.06)'], opacity: ['1', '0'] },
    { duration: 780, easing: 'ease-out', pseudoElement: '::view-transition-old(root)' },
  );
}

export function toggleTheme(anim: ThemeAnim): void {
  const next: Theme = readTheme() === 'dark' ? 'light' : 'dark';
  const apply = (): void => applyTheme(next);
  const doc = document as ViewTransitionDoc;

  if (!doc.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    apply();
    return;
  }

  const transition = doc.startViewTransition(apply);
  void transition.ready.then(() => {
    switch (anim) {
      case 'blinds':
        runBlinds();
        break;
      case 'wipe':
        runSkewWipe();
        break;
      case 'zoom':
        runZoomFlash();
        break;
      default:
        runDreamyTransition();
    }
  });
}
