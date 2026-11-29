import { mount } from 'svelte';
import App from './App.svelte';
import './app.css';
import { installState } from './lib/install.svelte';

const target = document.getElementById('app');
if (!target) {
  throw new Error('#app not found');
}

// Capture beforeinstallprompt before the first component mounts; otherwise the
// one-time event can be lost if the user navigates to the install button later.
installState.init();

mount(App, { target });

// The service worker makes the site installable on a phone and keeps the
// shell available when the network drops. It is disabled in dev so Vite HMR
// never serves stale modules.
if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {
      // Installation is a bonus: the site must work without it.
    });
  });
}
