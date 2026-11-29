type InstallPromptEvent = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
};

let deferred = $state<InstallPromptEvent | null>(null);
let installed = $state(false);
let started = false;

function isStandalone(): boolean {
  if (typeof window === 'undefined') {
    return false;
  }
  const nav = navigator as Navigator & { standalone?: boolean };
  return window.matchMedia('(display-mode: standalone)').matches || nav.standalone === true;
}

function isIOS(): boolean {
  if (typeof navigator === 'undefined') {
    return false;
  }
  return /iPad|iPhone|iPod/.test(navigator.userAgent);
}

/** Shared install state: capture beforeinstallprompt before any component mounts. */
export const installState = {
  get available(): boolean {
    return deferred !== null;
  },
  get installed(): boolean {
    return installed;
  },
  get standalone(): boolean {
    return isStandalone();
  },
  get ios(): boolean {
    return isIOS();
  },
  init(): void {
    if (started || typeof window === 'undefined') {
      return;
    }
    started = true;
    installed = isStandalone();
    window.addEventListener('beforeinstallprompt', (event) => {
      event.preventDefault();
      deferred = event as InstallPromptEvent;
    });
    window.addEventListener('appinstalled', () => {
      installed = true;
      deferred = null;
    });
  },
  async prompt(): Promise<'accepted' | 'dismissed' | 'unavailable'> {
    const event = deferred;
    if (!event) {
      return 'unavailable';
    }
    await event.prompt();
    const choice = await event.userChoice;
    deferred = null;
    if (choice.outcome === 'accepted') {
      installed = true;
    }
    return choice.outcome;
  },
};
