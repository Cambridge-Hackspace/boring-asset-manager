<script lang="ts">
  import { untrack } from 'svelte';
  import { request } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import type { DriverInfo, LabelStock, Printer, PrinterChanges, PrinterConnection } from '../../lib/models';
  import { describeChanges, describeStock, driverName, mediaFor, optionLabel, optionValueLabel, stockFor } from '../../lib/stock';
  import { bleAddress, parseBLEAddress } from '../../lib/bluetooth';
  import { workArea } from '../../lib/lasers';
  import ErrorMessage from '../../components/ErrorMessage.svelte';
  import type { Channel } from '../../lib/models';

  // Creates a printer, or edits one when printer is given. The form is
  // generated from the drivers' own descriptions.
  let {
    printer,
    drivers,
    stock = [],
    relays = [],
    onsaved,
    oncancel,
  }: { printer?: Printer; drivers: DriverInfo[]; stock?: LabelStock[]; relays?: string[]; onsaved: () => void; oncancel: () => void } = $props();

  const connectionHelp: Record<PrinterConnection['type'], string> = {
    tcp: '打印机的 IP 地址或主机名（未指定端口时使用 9100）：网络打印机，或 p910nd 之类的打印服务器。',
    device: 'BAM 服务器上的设备路径，例如 /dev/usb/lp0。必须在服务器的 [printers] devices 设置中允许该路径。',
    ipp: 'IPP 队列 URI，例如 ipp://cups.lan/printers/labels。该队列必须为 raw 模式。',
    windows: 'Windows 打印机名称或 \\\\host\\share。仅当 BAM 在 Windows 上运行时使用。',
    ble: '打印机的蓝牙地址，例如 7C:2F:80:A1:B2:C3。必须在服务器的 [printers] bluetooth 设置中允许该地址，并且服务器需要蓝牙（Linux 上为 BlueZ）。',
    browser:
      '通过支持 Web Bluetooth 的浏览器（例如 Android 或计算机上的 Chrome）经由浏览器自身的蓝牙进行打印：届时由打印的人选择打印机。服务器不需要蓝牙，后台打印程序无法向它打印。',
    openepaperlink: '接入点，例如 192.168.1.50，然后是 ?tag= 和标签的 MAC 地址，例如 192.168.1.50?tag=0000021E3D6F1234。',
    pull: '显示屏使用在“显示屏”下创建的令牌，从 BAM! 获取图像。',
    webhook: 'BAM! 用于发布图像的 webhook 渠道，在“通知”下设置。',
    paperlesspaper:
      '纸张的 ID，即其地址在 paperlesspaper Web 应用中末尾的 24 个字符，例如 65a1f0c2e4b3d5a6b7c8d9e0。paperlesspaper 的 API 密钥在“显示屏”下设置。',
    solum:
      '标签背面的代码，例如 04507B0AC391，然后可选地加上 ?page= 及其页码（1 到 10）。它必须属于在“显示屏”下设置的门店，并使用 SoluM 账户。',
  };

  // Connection types as the form offers them.
  const connectionNames: Record<PrinterConnection['type'], string> = {
    tcp: '网络（大多数标签打印机）',
    device: 'BAM 服务器上的设备',
    ipp: 'IPP / CUPS 队列',
    windows: 'Windows 打印机',
    ble: 'Bluetooth LE',
    browser: '浏览器的蓝牙',
    openepaperlink: 'OpenEPaperLink 接入点',
    pull: '由显示屏获取',
    webhook: 'Webhook',
    paperlesspaper: 'paperlesspaper 云端',
    solum: 'SoluM AIMS',
  };
  const printerConnections: PrinterConnection['type'][] = ['tcp', 'device', 'ipp', 'windows', 'ble', 'browser'];

  const initial = untrack(() => $state.snapshot(printer));
  let name = $state(initial?.name ?? '');
  let driver = $state(initial?.driver ?? untrack(() => drivers[0]?.driver) ?? '');
  let model = $state(initial?.model ?? '');
  let media = $state(initial?.media ?? '');
  let connType = $state<PrinterConnection['type']>(initial?.connection.type ?? 'tcp');
  // A Bluetooth LE printer's address is entered in parts: its Bluetooth
  // address, and the service and characteristics where they differ from
  // the driver's. A browser's has no Bluetooth address, and may set how
  // much one write carries.
  const bluetoothType = (t: PrinterConnection['type'] | undefined) => t === 'ble' || t === 'browser';
  const initialBLE = parseBLEAddress(bluetoothType(initial?.connection.type) ? initial!.connection.address : '');
  let address = $state(bluetoothType(initial?.connection.type) ? initialBLE.mac : (initial?.connection.address ?? ''));
  let ble = $state({ service: initialBLE.service, write: initialBLE.write, notify: initialBLE.notify, chunk: initialBLE.chunk });
  // The relay the printer is reached through (docs/relays.md); '' is this server.
  let relay = $state(initial?.connection.relay ?? '');
  // The relays offered: those paired, and the one the printer names even if it is not.
  const relayChoices = $derived([...new Set([...relays, ...(initial?.connection.relay ? [initial.connection.relay] : [])])]);
  // Options as entered: '' means unset (the driver's default).
  let options = $state<Record<string, string | boolean>>(
    Object.fromEntries(Object.entries(initial?.options ?? {}).map(([k, v]) => [k, typeof v === 'boolean' ? v : String(v)])),
  );
  let error = $state('');
  let busy = $state(false);
  // What saving would affect, shown before saving a change that affects
  // anything; saving again saves it.
  let affects = $state<string[]>([]);
  // Changing the printer again needs asking again.
  $effect(() => {
    void [name, driver, model, media, connType, address, relay, ble.service, ble.write, ble.notify, ble.chunk];
    affects = [];
  });

  const info = $derived(drivers.find((d) => d.driver === driver));
  // A display's driver takes only its own connections, and a printer's none of those.
  const connections = $derived(info?.display?.connections ?? printerConnections);
  $effect(() => {
    if (!connections.includes(connType)) connType = connections[0] ?? 'tcp';
  });
  // A display that pulls has no address, but a TRMNL's is its MAC address.
  const needsAddress = $derived((connType !== 'pull' || driver === 'trmnl') && connType !== 'browser');
  // The server's own connections never go through a relay, nor a browser's, nor a laser.
  const relayable = $derived(connType !== 'pull' && connType !== 'webhook' && connType !== 'paperlesspaper' && connType !== 'solum' && connType !== 'browser' && !info?.one_shot);
  // A laser's model, with its work area (docs/printing.md#lasers).
  const laser = $derived(info?.one_shot?.find((m) => m.id === model));
  // Its work area as the options set it, for a driver whose machines come in many sizes.
  const area = $derived(laser ? workArea(laser, { work_width_mm: Number(options.work_width_mm) || undefined, work_height_mm: Number(options.work_height_mm) || undefined }) : null);

  // Webhook channels, for a display pushed through one; read when first needed.
  let channels = $state<Channel[] | null>(null);
  $effect(() => {
    if (connType !== 'webhook' || channels !== null) return;
    channels = [];
    void request<{ channels: Channel[] }>('GET', '/notifiers').then(
      (r) => (channels = (r.channels ?? []).filter((c) => c.driver === 'webhook')),
      () => (channels = []),
    );
  });

  // The model, chosen from every driver's, sets the driver behind it.
  function chooseModel(key: string) {
    const at = key.indexOf('|');
    driver = key.slice(0, at);
    model = key.slice(at + 1);
  }
  // The built-in rolls this model takes.
  const builtIn = $derived(mediaFor(info, model));
  // Custom stock this model takes, if its driver takes any.
  const customStock = $derived(stockFor(info, model, stock));
  const customChosen = $derived(customStock.some((s) => s.id === media));

  // Keep model and media valid for the chosen driver.
  $effect(() => {
    if (!info) return;
    if (!info.models.includes(model)) model = info.models[0] ?? '';
    if (!builtIn.some((m) => m.id === media) && !customStock.some((s) => s.id === media)) media = builtIn[0]?.id ?? '';
  });

  function optionPayload(): Record<string, unknown> | null {
    const out: Record<string, unknown> = {};
    for (const opt of info?.options ?? []) {
      const v = options[opt.name];
      if (v === undefined || v === '') continue;
      if (opt.type === 'bool') {
        if (v !== opt.default) out[opt.name] = v;
      } else if (opt.type === 'int') {
        out[opt.name] = Number(v);
      } else if (v !== opt.default) {
        out[opt.name] = v;
      }
    }
    return Object.keys(out).length ? out : null;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    busy = true;
    const sentAddress =
      connType === 'ble'
        ? bleAddress({ ...initialBLE, ...ble, mac: address, chunk: '' })
        : connType === 'browser'
          ? bleAddress({ ...initialBLE, ...ble, mac: '' })
          : needsAddress
            ? address
            : '';
    const body = { name, driver, model, media, connection: { type: connType, address: sentAddress, ...(relay && relayable ? { relay } : {}) }, options: optionPayload() };
    try {
      if (initial) {
        const path = `/printers/${encodeURIComponent(initial.id)}`;
        if (!affects.length) {
          const { changes } = await request<{ changes: PrinterChanges }>('POST', `${path}/changes`, body);
          affects = describeChanges(changes);
          if (affects.length) return;
        }
        await request('PUT', path, body);
      } else {
        await request('POST', '/printers', body);
      }
      onsaved();
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }

  const pid = initial?.id ?? 'new';
</script>

<form class="card space-y-4" onsubmit={save}>
  <h2 class="text-lg font-semibold">{initial ? `编辑“${initial.name}”` : '新建打印机'}</h2>
  <div class="grid gap-4 sm:grid-cols-2">
    <div>
      <label class="label" for="{pid}-name">名称</label>
      <input id="{pid}-name" class="input" required bind:value={name} />
    </div>
    <div>
      <label class="label" for="{pid}-model">{info?.display ? '显示屏型号' : '打印机型号'}</label>
      <select id="{pid}-model" class="input" value="{driver}|{model}" onchange={(e) => chooseModel(e.currentTarget.value)}>
        {#each drivers as d (d.driver)}
          <optgroup label={driverName(d.driver)}>
            {#each d.models as m (m)}<option value="{d.driver}|{m}">{m}{d.model_dpi?.[m] ? ` (${d.model_dpi[m]} DPI)` : ''}</option>{/each}
          </optgroup>
        {/each}
      </select>
    </div>
    {#if info?.one_shot}
      <p class="text-sm text-zinc-600 dark:text-zinc-400 sm:self-end">
        激光机没有卷材：每个任务都会指定其材料和工件。{area ? ` 其工作区域为 ${area.work_width_mm} × ${area.work_height_mm} mm。` : ''}
      </p>
    {:else}
    <div>
      <label class="label" for="{pid}-media">{info?.display ? '屏幕' : '已装载卷材'}</label>
      <select id="{pid}-media" class="input" aria-describedby="{pid}-media-help" bind:value={media}>
        {#if customStock.length}
          <optgroup label="内置卷材">
            {#each builtIn as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
          </optgroup>
          <optgroup label="自定义标签纸">
            {#each customStock as s (s.id)}<option value={s.id}>{s.name} ({describeStock(s)})</option>{/each}
          </optgroup>
        {:else}
          {#each builtIn as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
        {/if}
      </select>
      <p id="{pid}-media-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
        {#if info?.display}
          显示屏的屏幕是一张与其尺寸对应的标签：该尺寸的模板会显示在其上。
        {:else}
          当前装载的标签：模切卷材装有预先切好的标签，连续卷材则按长度裁切。
        {/if}
        {#if info?.display}
          <!-- Nothing more to say of a screen. -->
        {:else if !info?.custom_stock}
          此驱动仅支持其自带的卷材。
        {:else if customChosen && info.custom_stock.note}
          {info.custom_stock.note}
        {:else}
          或者使用宽度不超过 {info.custom_stock.max_width_mm[model] ?? '?'} mm 的自定义标签纸，可在“标签纸”下添加。
        {/if}
      </p>
    </div>
    {/if}
  </div>

  <fieldset class="grid gap-4 sm:grid-cols-[auto_1fr]">
    <legend class="label">连接</legend>
    <div>
      <label class="text-xs" for="{pid}-conn">类型</label>
      <select id="{pid}-conn" class="input" bind:value={connType}>
        {#each connections as c (c)}<option value={c}>{connectionNames[c]}</option>{/each}
      </select>
    </div>
    <div>
      {#if connType === 'webhook'}
        <label class="text-xs" for="{pid}-address">Webhook 渠道</label>
        <select id="{pid}-address" class="input" required aria-describedby="{pid}-address-help" bind:value={address}>
          <option value="" disabled>选择渠道</option>
          {#each channels ?? [] as c (c.id)}<option value={c.id}>{c.name}{c.enabled ? '' : '（已关闭）'}</option>{/each}
        </select>
        <p id="{pid}-address-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">{connectionHelp[connType]}</p>
      {:else if needsAddress}
        <label class="text-xs" for="{pid}-address">{connType === 'pull' ? 'MAC 地址' : connType === 'paperlesspaper' ? '纸张 ID' : connType === 'solum' ? '标签代码' : '地址'}</label>
        <input id="{pid}-address" class="input font-mono" required aria-describedby="{pid}-address-help" bind:value={address} />
        <p id="{pid}-address-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
          {#if relay && relayable}
            在 {relay} 的网络上：由中继自己的允许列表决定是否可以访问它。
          {:else if connType === 'pull'}
            TRMNL 的 MAC 地址，例如 AA:BB:CC:DD:EE:FF，它会在自行设置时提供该地址。
          {:else}
            {connectionHelp[connType]}
          {/if}
        </p>
      {:else}
        <p class="text-xs text-zinc-600 dark:text-zinc-400" id="{pid}-address-help">{connectionHelp[connType]}</p>
      {/if}
    </div>
    {#if connType === 'ble' || connType === 'browser'}
      <div class="grid gap-4 sm:col-span-2 sm:grid-cols-3">
        <div>
          <label class="text-xs" for="{pid}-ble-service">服务</label>
          <input id="{pid}-ble-service" class="input font-mono" aria-describedby="{pid}-ble-help" placeholder={info?.ble?.service ?? '必填'} bind:value={ble.service} />
        </div>
        <div>
          <label class="text-xs" for="{pid}-ble-write">写入特征</label>
          <input id="{pid}-ble-write" class="input font-mono" aria-describedby="{pid}-ble-help" placeholder={info?.ble?.write ?? '必填'} bind:value={ble.write} />
        </div>
        <div>
          <label class="text-xs" for="{pid}-ble-notify">通知特征</label>
          <input id="{pid}-ble-notify" class="input font-mono" aria-describedby="{pid}-ble-help" placeholder={info?.ble ? (info.ble.notify ?? '无') : '可选'} bind:value={ble.notify} />
        </div>
        {#if connType === 'browser'}
          <div>
            <label class="text-xs" for="{pid}-ble-chunk">每次写入的字节数</label>
            <input id="{pid}-ble-chunk" class="input" inputmode="numeric" pattern="[0-9]*" aria-describedby="{pid}-chunk-help" placeholder="20" bind:value={ble.chunk} />
            <p id="{pid}-chunk-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">
              浏览器无法获知其到打印机的连接能承载多少数据，因此每次写入 20 字节，任何连接都能接受。如果打印机可以接受更多，可将其提高，最高 512。
            </p>
          </div>
        {/if}
        <p id="{pid}-ble-help" class="text-xs text-zinc-600 sm:col-span-3 dark:text-zinc-400">
          {#if info?.ble}
            UUID，例如 fff0 或 0000fff0-0000-1000-8000-00805f9b34fb。留空则使用驱动自带的 UUID。
          {:else}
            UUID，例如 fff0 或 0000fff0-0000-1000-8000-00805f9b34fb，请参见打印机的文档：此驱动没有自带 UUID。
          {/if}
        </p>
      </div>
    {/if}
    {#if relayChoices.length && relayable}
      <div class="sm:col-span-2">
        <label class="text-xs" for="{pid}-relay">通过以下方式访问</label>
        <select id="{pid}-relay" class="input" bind:value={relay}>
          <option value="">此服务器</option>
          {#each relayChoices as r (r)}<option value={r}>中继 {r}</option>{/each}
        </select>
      </div>
    {/if}
  </fieldset>

  {#if info?.options?.length}
    <fieldset class="grid gap-4 sm:grid-cols-2">
      <legend class="label">选项</legend>
      {#each info.options as opt (opt.name)}
        {@const oid = `${pid}-opt-${opt.name}`}
        <div>
          {#if opt.type === 'bool'}
            <label class="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={(options[opt.name] ?? opt.default) === true}
                onchange={(e) => (options[opt.name] = e.currentTarget.checked)}
                aria-describedby="{oid}-help"
              />
              {optionLabel(opt.name)}
            </label>
          {:else}
            <label class="text-xs" for={oid}>{optionLabel(opt.name)}</label>
            {#if opt.values?.length}
              <select
                id={oid}
                class="input"
                aria-describedby="{oid}-help"
                value={String(options[opt.name] ?? opt.default ?? '')}
                onchange={(e) => {
                  // Blank, for an option with no default, keeps the printer's own setting.
                  if (e.currentTarget.value === '') delete options[opt.name];
                  else options[opt.name] = e.currentTarget.value;
                }}
              >
                {#if opt.default === null || opt.default === undefined}<option value="">打印机默认值</option>{/if}
                {#each opt.values as v (v)}<option value={v}>{optionValueLabel(v)}{v === opt.default ? '（默认）' : ''}</option>{/each}
              </select>
            {:else}
              <input
                id={oid}
                class="input"
                type={opt.type === 'int' ? 'number' : 'text'}
                placeholder={opt.default === null || opt.default === undefined ? '打印机默认值' : String(opt.default)}
                aria-describedby="{oid}-help"
                value={String(options[opt.name] ?? '')}
                oninput={(e) => (options[opt.name] = e.currentTarget.value)}
              />
            {/if}
          {/if}
          <p id="{oid}-help" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400">{opt.description}</p>
        </div>
      {/each}
    </fieldset>
  {/if}

  <ErrorMessage {error} />
  {#if affects.length}
    <div class="space-y-2 rounded-md border border-amber-300 p-3 dark:border-amber-700" role="group" aria-labelledby="{pid}-affects">
      <p id="{pid}-affects" class="text-sm font-medium">保存此更改将影响：</p>
      <ul class="list-disc space-y-1 pl-5 text-sm text-amber-900 dark:text-amber-200">
        {#each affects as a (a)}<li>{a}</li>{/each}
      </ul>
    </div>
  {/if}
  <div class="flex gap-2">
    <button type="submit" class="btn-primary" disabled={busy}>{initial ? (affects.length ? '仍然保存' : '保存') : '创建打印机'}</button>
    {#if affects.length}
      <button type="button" class="btn-secondary" onclick={() => (affects = [])}>继续编辑</button>
    {/if}
    <button type="button" class="btn-secondary" onclick={oncancel}>取消</button>
  </div>
</form>
