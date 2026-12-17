<script lang="ts">
  // Where an asset came from (docs/data-model.md#purchases), on its page:
  // read-only, changed in the asset's form.
  import { attachmentUrl, type AssetWithDetails } from '../lib/models';
  import { hasPurchase, priceText, warrantyEnded } from '../lib/purchases';

  let { asset, canEdit = false }: { asset: AssetWithDetails; canEdit?: boolean } = $props();

  const p = $derived(asset.purchase);
</script>

{#if hasPurchase(p) || canEdit}
  <section aria-labelledby="purchase-heading">
    <h2 id="purchase-heading" class="section-title mb-3">采购</h2>
    {#if p && hasPurchase(p)}
      <dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-3 text-sm">
        {#if p.vendor_id}
          <dt class="text-zinc-600 dark:text-zinc-400">供应商</dt>
          <dd><a class="inline-flex min-h-11 items-center underline" href="/vendors/{encodeURIComponent(p.vendor_id)}">{p.vendor_name}</a></dd>
        {/if}
        {#if p.order_date}
          <dt class="text-zinc-600 dark:text-zinc-400">下单日期</dt>
          <dd>{p.order_date}</dd>
        {/if}
        {#if p.received_date}
          <dt class="text-zinc-600 dark:text-zinc-400">到货日期</dt>
          <dd>{p.received_date}</dd>
        {/if}
        {#if p.price}
          <dt class="text-zinc-600 dark:text-zinc-400">价格</dt>
          <dd>{priceText(p)}</dd>
        {/if}
        {#if p.order_number}
          <dt class="text-zinc-600 dark:text-zinc-400">订单号</dt>
          <dd>{p.order_number}</dd>
        {/if}
        {#if p.warranty_end}
          <dt class="text-zinc-600 dark:text-zinc-400">保修</dt>
          <dd>{warrantyEnded(p.warranty_end) ? '已过期' : '到期'} {p.warranty_end}</dd>
        {/if}
        {#if p.invoice_attachment_id}
          <dt class="text-zinc-600 dark:text-zinc-400">发票</dt>
          <dd>
            <a class="inline-flex min-h-11 items-center underline" href={attachmentUrl('asset', asset.asset.id, p.invoice_attachment_id)} download={p.invoice_name}>{p.invoice_name}</a>
          </dd>
        {/if}
      </dl>
      {#if p.prices_hidden}
        <p class="mt-3 text-sm text-zinc-600 dark:text-zinc-400" data-prices-hidden>其价格、订单号和发票已隐藏：查看需要「查看价格」权限。</p>
      {/if}
    {:else}
      <p class="text-sm text-zinc-600 dark:text-zinc-400">尚未记录来源信息。编辑资产可补充供应商、价格和保修。</p>
    {/if}
  </section>
{/if}
