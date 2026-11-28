// Переключение темы с разными переходами.
//
// Все варианты используют View Transitions API: браузер снимает «до» и «после»,
// а мы анимируем псевдоэлементы. Геометрия у вариантов разная, поэтому переходы
// читаются по-разному: растворение, жалюзи, косая шторка, вспышка с зумом.

export type Theme = 'light' | 'dark';
export type ThemeAnim = 'collapse' | 'dissolve' | 'blinds' | 'wipe' | 'zoom';

export const themeAnims: ThemeAnim[] = ['collapse', 'dissolve', 'blinds', 'wipe', 'zoom'];

export const themeAnimLabels: Record<ThemeAnim, string> = {
  collapse: 'Сжатие в центр',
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
  return 'collapse';
}

export function saveAnim(anim: ThemeAnim): void {
  try {
    localStorage.setItem('rp-anim', anim);
  } catch (error) {
    void error;
  }
}

function runCollapse(): void {
  // Старая тема сжимается к центру и исчезает, новая появляется сразу
  // резкой: никакого блюра ни в процессе, ни после.
  const root = document.documentElement;
  root.classList.add('vt-collapse');
  document.documentElement
    .animate(
      [
        { transform: 'scale(1)', opacity: 1 },
        { transform: 'scale(0.72)', opacity: 0 },
      ],
      {
        duration: 720,
        easing: 'cubic-bezier(.4, 0, .2, 1)',
        fill: 'both',
        pseudoElement: '::view-transition-old(root)',
      },
    )
    .finished.finally(() => root.classList.remove('vt-collapse'));
}

function runDreamyTransition(): void {
  // Три ступени: плотный блюр со свечением -> смягчение -> резкость.
  // Старый слой уходит медленнее и теряет насыщенность, поэтому смена темы
  // читается как «проявление», а не как переключение картинки.
  const incoming: Keyframe[] = [
    {
      offset: 0,
      opacity: 0,
      filter: 'blur(30px) saturate(0.55) brightness(1.14)',
      transform: 'scale(1.05)',
      easing: 'cubic-bezier(.18,.72,.28,1)',
    },
    {
      offset: 0.55,
      opacity: 1,
      filter: 'blur(6px) saturate(1.04) brightness(1.03)',
      transform: 'scale(1.012)',
      easing: 'cubic-bezier(.32,.68,.32,1)',
    },
    {
      offset: 1,
      opacity: 1,
      filter: 'blur(0px) saturate(1) brightness(1)',
      transform: 'scale(1)',
    },
  ];

  const outgoing: Keyframe[] = [
    {
      offset: 0,
      opacity: 1,
      filter: 'blur(0px) saturate(1) brightness(1)',
      transform: 'scale(1)',
      easing: 'cubic-bezier(.4,0,.6,1)',
    },
    {
      offset: 1,
      opacity: 0,
      filter: 'blur(18px) saturate(0.78) brightness(0.94)',
      transform: 'scale(0.982)',
    },
  ];

  document.documentElement.animate(incoming, {
    duration: 1000,
    fill: 'both',
    pseudoElement: '::view-transition-new(root)',
  });
  document.documentElement.animate(outgoing, {
    duration: 880,
    fill: 'both',
    pseudoElement: '::view-transition-old(root)',
  });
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
      case 'collapse':
        runCollapse();
        break;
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
