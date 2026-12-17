<!--
  Someone whose role requires two-factor sign-in, and who has no second
  factor, sets one up before anything else opens
  (docs/access.md#requiring-two-factor-sign-in).
-->
<script lang="ts">
  import { session } from '../lib/session.svelte';
  import TwoFactorSection from './TwoFactorSection.svelte';
</script>

<main id="main" class="mx-auto mt-16 max-w-xl space-y-4 px-4">
  <h1 class="text-2xl font-bold">设置两步验证</h1>
  <p class="text-sm">
    你拥有的某个角色要求使用第二重因素登录。请添加通行密钥，或在手机上设置验证器应用以继续；
    在此之前，这里的其他内容都不会打开。
  </p>
  <TwoFactorSection ondone={() => void session.load()} />
  <p class="text-sm">
    已登录为 {session.user?.name || session.user?.email}。
    <button type="button" class="underline" onclick={() => session.signOut()}>退出登录</button>
  </p>
</main>
