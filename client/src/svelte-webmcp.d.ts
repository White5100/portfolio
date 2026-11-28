import 'svelte/elements';

declare module 'svelte/elements' {
  interface HTMLAttributes<T> {
    toolname?: string;
    tooldescription?: string;
    toolparamdescription?: string;
    toolautosubmit?: boolean;
  }
}
