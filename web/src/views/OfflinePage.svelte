<script lang="ts">
  // What an installed BAM! shows when it opens with no connection
  // (docs/installing.md#offline), rather than an error: its shell is kept,
  // but what it shows comes from the server.
  let { onretry }: { onretry: () => void } = $props();
</script>

<main class="mx-auto max-w-md space-y-4 p-8">
  <h1 class="text-2xl font-bold">你已离线</h1>
  <p>BAM! 从这里无法连接服务器。恢复连接后即可重新打开。</p>
  <button type="button" class="btn-primary" onclick={onretry}>重试</button>
</main>
