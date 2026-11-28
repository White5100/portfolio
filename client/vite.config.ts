import { defineConfig, type Plugin } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';

/**
 * Inline the single entry CSS file into index.html.
 *
 * The app CSS is only ~4.6 KiB compressed and it is the only render-blocking
 * request. Inlining it removes one round trip before first paint.
 */
function inlineEntryCss(): Plugin {
  return {
    name: 'routeproof-inline-entry-css',
    apply: 'build',
    enforce: 'post',
    transformIndexHtml(html, ctx) {
      if (!ctx.bundle) {
        return html;
      }
      for (const [fileName, output] of Object.entries(ctx.bundle)) {
        if (output.type !== 'asset' || !fileName.endsWith('.css')) {
          continue;
        }
        const css =
          typeof output.source === 'string'
            ? output.source
            : new TextDecoder().decode(output.source);
        const escaped = fileName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        const link = new RegExp(`<link[^>]*href="[^"]*${escaped}"[^>]*>`);
        if (!link.test(html)) {
          continue;
        }
        html = html.replace(link, `<style>${css}</style>`);
        delete ctx.bundle[fileName];
      }
      return html;
    },
  };
}

export default defineConfig({
  plugins: [svelte(), tailwindcss(), inlineEntryCss()],
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    sourcemap: true,
  },
});
