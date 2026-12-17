<script lang="ts">
  import { permissionLabel } from '../lib/permissions';
  import type { Route } from '../routes';

  // Shown when the user lacks every permission a route needs: which page,
  // and what it needs.
  let { route }: { route?: Route } = $props();

  const needs = $derived((route?.permissions ?? []).map(permissionLabel));
</script>

<h1 class="text-2xl font-bold">无权访问</h1>
<p class="mt-2">
  {#if route && needs.length}
    {route.title} 需要{needs.length === 1 ? '' : '以下权限之一：'}<strong>{needs.join(' 或 ')}</strong>，但你的账号没有所需的权限。请联系本处的用户管理员。
  {:else}
    你的账号无权打开此页面。
  {/if}
  <a class="underline" href="/">返回首页</a>。
</p>
