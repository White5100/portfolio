<script lang="ts">
  import type { Snippet } from 'svelte';
  import SideNav from './SideNav.svelte';
  import TopBar from './TopBar.svelte';

  let { children }: { children: Snippet } = $props();
</script>

<div class="min-h-dvh bg-bg text-text">
  <TopBar />
  <div class="mx-auto flex w-full max-w-[1600px] gap-4 px-3 py-4 lg:px-6">
    <SideNav />
    <main class="min-w-0 flex-1 pb-10">
      {@render children()}
    </main>
  </div>
</div>
