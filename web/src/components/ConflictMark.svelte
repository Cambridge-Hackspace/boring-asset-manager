<script lang="ts">
  // The yellow triangle marking a scan template chosen by a tie between
  // categories as close as each other (docs/scanning.md).
  let { label = '扫码模板由并列分类选定' }: { label?: string } = $props();
</script>

<span class="text-amber-500" role="img" aria-label={label} title={label}>⚠</span>
