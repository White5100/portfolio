<script lang="ts">
  import BackButton from '../components/BackButton.svelte';
  import InstallApp from '../components/InstallApp.svelte';
  import { copy } from '../lib/i18n';

  const sections = $derived([
    { title: copy.about.taskTitle, text: copy.about.task },
    { title: copy.about.whatTitle, text: copy.about.what },
    { title: copy.about.howTitle, text: copy.about.how },
    { title: copy.about.stackTitle, text: copy.about.stack },
    { title: copy.about.dataTitle, text: copy.about.data },
    { title: copy.about.teamTitle, text: copy.about.team },
  ]);
</script>

<section class="space-y-4">
  <BackButton label={copy.about.back} />

  <header>
    <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.about.title}</h1>
    <p class="mt-1 text-sm text-muted">{copy.about.subtitle}</p>
  </header>

  <div class="space-y-3">
    {#each sections as section}
      <article class="rounded-xl border border-border bg-surface p-4">
        <h2 class="text-sm font-semibold">{section.title}</h2>
        <p class="mt-1 text-sm leading-relaxed text-muted">{section.text}</p>
      </article>
    {/each}
  </div>

  <div class="flex flex-col gap-2 text-sm">
    <a class="text-accent underline underline-offset-2" href="#/api-access">
      {copy.about.apiLink}
    </a>
    <a
      class="text-accent underline underline-offset-2"
      href="https://gitlab.com/niktar411/routeproof"
      target="_blank"
      rel="noopener noreferrer"
    >
      {copy.about.gitlabLink}
    </a>
  </div>

  <InstallApp />
</section>
