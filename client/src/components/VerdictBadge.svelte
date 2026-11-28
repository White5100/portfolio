<script lang="ts">
  import { copy } from '../lib/i18n';

  let { verdict }: { verdict: 'pass' | 'fail' } = $props();
</script>

<span
  class={`inline-flex items-center rounded-md border px-2.5 py-1 text-xs font-semibold ${
    verdict === 'pass'
      ? 'border-success/40 bg-success/10 text-success'
      : 'border-danger/40 bg-danger/10 text-danger'
  }`}
>
  {verdict === 'pass' ? copy.common.pass : copy.common.fail}
</span>
