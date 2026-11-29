import { mount } from 'svelte';
import App from './App.svelte';
import './app.css';

const target = document.getElementById('app');
if (!target) {
  throw new Error('#app not found');
}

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
