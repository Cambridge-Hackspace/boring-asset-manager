<script lang="ts">
  import { router } from '../lib/router.svelte';
  import { signInPath } from '../lib/session.svelte';

  // For a visitor who is not signed in, when what they opened is not public
  // or does not exist: the server does not say which (docs/access.md).
  let { what = '此资产' }: { what?: string } = $props();
</script>

<h1 class="mb-2 text-2xl font-bold">登录后查看{what}</h1>
<p class="mb-4 text-sm text-zinc-700 dark:text-zinc-300">未登录访客无法查看，或者编号或地址有误。</p>
<a class="btn-primary" href={signInPath(router.path + router.search)}>登录</a>
