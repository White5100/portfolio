<script lang="ts">
  import BackButton from '../components/BackButton.svelte';
  import { copy } from '../lib/i18n';

  const sections = $derived([
    { title: copy.privacy.operatorTitle, text: copy.privacy.operator },
    { title: copy.privacy.dataTitle, text: copy.privacy.data },
    { title: copy.privacy.purposeTitle, text: copy.privacy.purpose },
    { title: copy.privacy.basisTitle, text: copy.privacy.basis },
    { title: copy.privacy.termTitle, text: copy.privacy.term },
    { title: copy.privacy.rightsTitle, text: copy.privacy.rights },
  ]);
</script>

<section class="space-y-4">
  <BackButton label={copy.privacy.back} />

  <header>
    <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.privacy.title}</h1>
    <p class="mt-1 text-sm text-muted">{copy.privacy.subtitle}</p>
  </header>

  <div class="space-y-3">
    {#each sections as section}
      <article class="rounded-xl border border-border bg-surface p-4">
        <h2 class="text-sm font-semibold">{section.title}</h2>
        <p class="mt-1 text-sm leading-relaxed text-muted">{section.text}</p>
      </article>
    {/each}
  </div>

  <a class="inline-block text-sm text-accent underline underline-offset-2" href="#/cookies">
    {copy.cookie.cookiePolicy}
  </a>
</section>
