import type { Page } from '@playwright/test';
import { unique } from './fixtures';

// Every view, with data that shows each of its states: for the accessibility
// audit (a11y.spec.ts) and the look's gate (gate.spec.ts, #156). Each is a path
// and the heading it shows, or '' for one named after its contents.

export async function seedViews(page: Page): Promise<[string, string][]> {
  const request = page.context().request;
  const post = async (path: string, body: unknown) => (await (await request.post('/api/v1' + path, { data: body })).json()) as any;
  // A field with a long key, and a token holding a role, so their lists show
  // a row each, as narrow as a phone makes them.
  await post('/fields', { key: unique('bearing_bore_in_millimeters').replace(/-/g, '_'), label: unique('Bearing bore in millimeters'), validation_type: 'number' });
  const reader = await post('/roles', { name: unique('Readers'), description: '', permissions: ['assets.read'] });
  await post('/tokens', { name: unique('Stock dashboard'), role_ids: [reader.role.id] });
  const cat = await post('/categories',{ name: unique('A11y'), color_hex: '#7c3aed', is_consumable: true, is_lendable: true, is_running_low: true });
  const asset = await post('/assets', { name: unique('Ladder'), category_ids: [cat.category.id] });
  // Counted by quantity and running low, with some history.
  const screws = await post('/assets', { name: unique('Screws'), stock: { quantity: 30, unit: 'pcs', low_stock_threshold: 20 } });
  await post(`/assets/${screws.asset.asset.id}/quantity`, { adjust: -15 });
  const archived = await post('/assets', { name: unique('Old saw'), generator_keys: [{ generator_type: 'qr', assigned_code: unique('OLD').toUpperCase() }] });
  await request.delete(`/api/v1/assets/${archived.asset.asset.id}`);
  // With a photo.
  await request.post(`/api/v1/assets/${asset.asset.asset.id}/photos`, {
    multipart: {
      file: {
        name: 'ladder.png',
        mimeType: 'image/png',
        buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64'),
      },
    },
  });
  // And a document, which downloads, as does one on its category.
  for (const owner of [`assets/${asset.asset.asset.id}`, `categories/${cat.category.id}`]) {
    await request.post(`/api/v1/${owner}/attachments`, {
      multipart: { file: { name: 'manual.txt', mimeType: 'text/plain', buffer: Buffer.from('How to climb a ladder.') } },
    });
  }
  // In a box, so its page shows a location and links.
  const box = await post('/assets', { name: unique('Box') });
  const broadTerm = await post('/terms', { label: unique('A11y filament'), alt_labels: [unique('a11y strand')], note: 'Wound on a spool.' });
  const narrowTerm = await post('/terms', { label: unique('A11y TPU') });
  await request.put(`/api/v1/terms/${narrowTerm.term.id}/links/broader/${broadTerm.term.id}`);
  const { relation_types } = await (await request.get('/api/v1/relation-types')).json();
  const contains = relation_types.find((r: { name: string }) => r.name === 'contains');
  await post(`/assets/${box.asset.asset.id}/links`, { type_id: contains.id, asset_id: asset.asset.asset.id, outgoing: true });
  // It depends on a compressor, for its Graph tab and its category's Graph page.
  const compressor = await post('/assets', { name: unique('Compressor'), category_ids: [cat.category.id] });
  const dependsOn = relation_types.find((r: { name: string }) => r.name === 'depends on');
  await post(`/assets/${asset.asset.asset.id}/links`, { type_id: dependsOn.id, asset_id: compressor.asset.asset.id, outgoing: true });
  // Out of service, so its page, the list and the home page show it.
  await request.put(`/api/v1/assets/${asset.asset.asset.id}/condition`, { data: { condition: 'out_of_service', note: 'Wobbly rung' } });
  const { template } = await post('/templates', {
    name: unique('A11y'), units: 'mm', width: 62, height: 29, dpi: 300,
    elements: [{ type: 'text', x: 2, y: 2, width: 50, height: 10, font_size: 12, content_binding: '{{asset.name}}' }],
  });

  const { reports } = await (await request.get('/api/v1/reports')).json();
  const charts = await post('/reports', {
    name: unique('Charts'),
    spec: {
      filter: {},
      sections: [
        { type: 'chart', title: 'By category', chart: 'bar', group_by: 'category', measure: 'assets' },
        { type: 'chart', title: 'By unit', chart: 'donut', group_by: 'unit', measure: 'quantity' },
        { type: 'chart', title: 'Used', chart: 'line', measure: 'used', period: 'week' },
      ],
    },
  });
  // A hook its category offers, for the asset and hooks pages.
  const identify = await post('/hooks', { key: unique('identify').toLowerCase(), label: 'Identify', confirm: 'Light it up?' });
  await request.put(`/api/v1/categories/${cat.category.id}/hooks`, { data: { hooks: [{ hook_id: identify.hook.id, cascades: true }] } });
  // A printer in a pool, for the printers page.
  const a11yPrinter = await post('/printers', { name: unique('A11y QL'), driver: 'brother_ql', model: 'QL-810W', media: 'dk-22205', connection: { type: 'tcp', address: '127.0.0.1:9' } });
  await post('/printer-pools', { name: unique('A11y pool'), members: [{ printer_id: a11yPrinter.printer.id, share: 2 }] });
  // Custom stock loaded in a Rollo, for the printers page's stock.
  const bins = await post('/label-stock', { name: unique('A11y bins'), width_mm: 60, length_mm: 40, gap_mm: 3 });
  await post('/printers', { name: unique('A11y Rollo'), driver: 'tspl', model: 'Rollo X1038', media: bins.stock.id, connection: { type: 'tcp', address: '127.0.0.1:9' } });
  // An e-paper display that pulls, with a token, for the displays page.
  const a11yDisplay = await post('/printers', { name: unique('A11y shelf'), driver: 'display', model: '2.9in-296x128-bwr', media: '2.9in-296x128-bwr', connection: { type: 'pull' } });
  await post(`/displays/${a11yDisplay.printer.id}/tokens`, { name: 'Shelf frame' });
  // A laser, simulated, for the lasers page.
  await post('/printers', { name: unique('A11y laser'), driver: 'test-laser', model: 'panel', connection: { type: 'tcp', address: 'a11y-laser.test' } });
  // One waiting for the QL with its name where the QL does not print, so
  // the spool shows a warning.
  const edge = await post('/templates', {
    name: unique('A11y edge'), units: 'mm', width: 62, height: 29, dpi: 300,
    elements: [{ type: 'text', x: 0, y: 2, width: 50, height: 10, font_size: 12, content_binding: '{{asset.name}}' }],
  });
  // An adaptive template whose code gives way to its name, for the
  // editor's adaptive settings and previews.
  const adaptive = await post('/templates', {
    name: unique('A11y adaptive'), units: 'mm', width: 62, height: 29, dpi: 300, sizing: 'adaptive',
    adapt: { min_width: 25, max_width: 102, min_height: 12, max_height: 60, continuous_length: 'proportional' },
    elements: [
      { type: 'generator', generator_type: 'qr', x: 2, y: 2, width: 25, height: 25, anchor_x: 'start', min_size: 15, when_too_small: 'alternative',
        alternative: { type: 'text', content_binding: '{{asset.name}}', font_size: 8 } },
      { type: 'text', x: 30, y: 2, width: 30, height: 10, font_size: 12, anchor_x: 'both', content_binding: '{{asset.name}}' },
    ],
  });
  const clamp = await post('/assets', { name: unique('Clamp') });
  await post('/spool', { asset_ids: [clamp.asset.asset.id], template_id: edge.template.id, destination: `printer:${a11yPrinter.printer.id}` });
  // Labels waiting in the print queue, one ready and one with problems.
  await post('/spool', { asset_ids: [asset.asset.asset.id], template_id: template.id, destination: 'download' });
  await post('/spool', { asset_ids: [box.asset.asset.id] });
  // And one downloaded, for the Jobs and Printed views.
  await post('/spool', { asset_ids: [screws.asset.asset.id], template_id: template.id, destination: 'download' });
  // A flow over the category, from its starter, for the flow pages.
  const { starters } = await (await request.get(`/api/v1/flow-starters?category_ids=${cat.category.id}`)).json();
  const flowSlug = unique('a11y-leave').toLowerCase();
  await post('/flows', { slug: flowSlug, name: unique('Leave it'), definition: starters[0].definition });
  // And one whose form asks every type of question (#174), for the run page.
  const askSlug = unique('a11y-ask').toLowerCase();
  await post('/flows', {
    slug: askSlug,
    name: unique('Ask it all'),
    definition: {
      version: 2,
      category_ids: [cat.category.id],
      steps: [
        {
          id: 'about',
          kind: 'form',
          title: 'About it',
          questions: [
            { key: 'name', label: 'What is it?', type: 'text', required: true },
            { key: 'note', label: 'Anything else?', type: 'long_text', help: 'Where it came from' },
            { key: 'boards', label: 'How many?', type: 'number' },
            { key: 'back', label: 'Back by', type: 'date', default: '{today}' },
            { key: 'fragile', label: 'Fragile?', type: 'yes_no', default: 'no' },
            { key: 'wood', label: 'Which wood?', type: 'choice', options: [{ value: 'oak', label: 'Oak' }, { value: 'pine', label: 'Pine' }] },
            { key: 'photo', label: 'A photo', type: 'photo' },
          ],
        },
        { id: 'done', kind: 'done', title: 'Done' },
      ],
    },
  });
  // A search page over the category (#397), searched, for the kiosk page.
  const kioskSlug = unique('a11y-kiosk').toLowerCase();
  await post('/flows', {
    slug: kioskSlug,
    name: unique('Find it'),
    definition: { version: 2, public: true, category_ids: [cat.category.id], steps: [{ id: 'search', kind: 'search', title: 'Find something', columns: ['where', 'categories', 'stock', 'codes'], reset_after: 0 }] },
  });
  // A vendor with a contact, notes and a document, that the running-low
  // category is bought from, for the vendor pages, the category's Vendors
  // tab and the home page's reorder link.
  const vendor = await post('/vendors', {
    name: unique('A11y supplies'),
    website: 'https://supplies.example',
    account_number: 'ACC-1001',
    address: '1 High Street\nCambridge',
    notes: 'Ask for **trade** prices. [Price list](https://supplies.example/prices)',
    contacts: [{ name: 'Ada', role: 'sales', email: 'ada@supplies.example', phone: '+44 1223 555010' }],
  });
  await request.post(`/api/v1/vendors/${vendor.vendor.id}/attachments`, {
    multipart: { file: { name: 'prices.txt', mimeType: 'text/plain', buffer: Buffer.from('Screws: 2p each.') } },
  });
  await request.put(`/api/v1/categories/${cat.category.id}/vendors`, { data: { vendor_ids: [vendor.vendor.id] } });
  // What it sells (#219): the running-low category and the screws counted by
  // quantity, each preferred, for the Catalog tabs, the screws' page and the
  // home page's running-low list.
  await post('/catalog', {
    vendor_id: vendor.vendor.id, category_id: cat.category.id, part_number: 'SP-120', description: 'Sandpaper, 120 grit',
    url: 'https://supplies.example/sp-120', pack_size: 50, pack_unit: 'sheets', price: '12.50', currency: 'GBP', price_checked: '2026-11-01', preferred: true,
  });
  await post('/catalog', { vendor_id: vendor.vendor.id, asset_id: screws.asset.asset.id, part_number: 'M3-100', pack_size: 100, pack_unit: 'pcs', price: '4', currency: 'GBP', preferred: true });
  // Comments in Markdown on the category and the asset, with a heading, a
  // task list and a table, for the asset page and the Comments tab.
  await post(`/categories/${cat.category.id}/comments`, { body: '## Care\n\n- [x] Oiled\n- [ ] Sharpened\n\n| Part | Size |\n|---|---|\n| Belt | 10 mm |' });
  await post(`/assets/${asset.asset.asset.id}/comments`, { body: 'The left motor makes a **noise** above 50%.' });
  // The asset was bought from it, for the asset's Purchase section and the
  // vendor's Assets tab.
  await request.put(`/api/v1/assets/${asset.asset.asset.id}`, {
    data: { purchase: { vendor_id: vendor.vendor.id, order_date: '2026-01-05', price: '129.99', currency: 'GBP', order_number: 'PO-17', warranty_end: '2028-01-09' } },
  });
  // A maintenance contract with it, covering the asset and the category,
  // with a document, for the contract pages, the vendor's and category's
  // Contracts tabs and the asset's Contracts section.
  const contract = await post('/contracts', {
    vendor_id: vendor.vendor.id,
    kind: 'maintenance',
    name: unique('A11y upkeep'),
    reference: 'MA-9',
    start_date: '2026-07-01',
    end_date: '2099-06-30',
    auto_renews: true,
    notice_days: 30,
    cost: '1200',
    currency: 'GBP',
    billing: 'yearly',
    notes: 'Call **first**.',
    asset_ids: [asset.asset.asset.id],
    category_ids: [cat.category.id],
  });
  await request.post(`/api/v1/contracts/${contract.contract.id}/attachments`, {
    multipart: { file: { name: 'contract.txt', mimeType: 'text/plain', buffer: Buffer.from('Terms.') } },
  });
  // A purchase order to it (#222), placed, with a catalog line for the
  // screws and a free one, for the order pages, the vendor's Orders tab,
  // the receive page and the running-low list's "On order".
  const order = await post('/purchase-orders', {
    vendor_id: vendor.vendor.id, deliver_to: 'The Hackspace\n1 Workshop Lane', notes: 'Ring the **back** door.', expected_on: '2026-01-01',
    lines: [{ catalog_entry_id: (await (await request.get(`/api/v1/catalog?asset_id=${screws.asset.asset.id}`)).json()).entries[0].id, quantity: 2 }, { description: 'Delivery', quantity: 1, unit_price: '5' }],
  });
  await post(`/purchase-orders/${order.order.id}/place`, { ordered_on: '2025-12-20' });
  // A guide for the assistant (docs/assistant.md), for its page and poster.
  const guideSlug = unique('a11y-guide').toLowerCase();
  await post('/assistant/guides', { slug: guideSlug, name: unique('Record the shop'), purpose: 'Walk through what is here.', enabled: true, questions: ['What is here?'] });
  const { entries } = await (await request.get('/api/v1/spool')).json();
  const screwsLabel = entries.find((e: { asset_id: string }) => e.asset_id === screws.asset.asset.id);
  await request.post('/api/v1/spool/download', { data: { entry_ids: [screwsLabel.id], format: 'pdf' } });
  return [
    ['/', 'Welcome'],
    ['/assets', 'Assets'],
    ['/assets/new', 'New asset'],
    ['/assets/import', 'Import assets'],
    [`/assets/${asset.asset.asset.id}`, ''],
    [`/assets/${asset.asset.asset.id}/edit`, 'Edit asset'],
    [`/assets/${asset.asset.asset.id}?tab=graph`, ''],
    [`/assets/graph?category=${cat.category.id}`, ''],
    [`/assets/${screws.asset.asset.id}`, ''],
    [`/assets/${screws.asset.asset.id}/edit`, 'Edit asset'],
    [`/scan/${screws.asset.asset.id}`, ''],
    ['/scan', 'Scan a label'],
    ['/assets?archived=true', 'Assets'],
    ['/assets?condition=problem', 'Assets'],
    [`/assets/${archived.asset.asset.id}`, ''],
    ['/categories', 'Categories'],
    [`/categories/${cat.category.id}`, ''],
    [`/categories/${cat.category.id}?tab=fields`, ''],
    [`/categories/${cat.category.id}?tab=stock`, ''],
    [`/categories/${cat.category.id}?tab=labels`, ''],
    [`/categories/${cat.category.id}?tab=icon`, ''],
    [`/categories/${cat.category.id}?tab=links`, ''],
    [`/categories/${cat.category.id}?tab=attachments`, ''],
    [`/categories/${cat.category.id}?tab=scopes`, ''],
    [`/categories/${cat.category.id}?tab=vendors`, ''],
    [`/categories/${cat.category.id}?tab=contracts`, ''],
    [`/categories/${cat.category.id}?tab=catalog`, ''],
    [`/categories/${cat.category.id}?tab=comments`, ''],
    ['/categories/new', 'New category'],
    ['/vendors', 'Vendors'],
    ['/vendors?q=nothing+matches+this', 'Vendors'],
    ['/vendors/new', 'New vendor'],
    [`/vendors/${vendor.vendor.id}`, ''],
    [`/vendors/${vendor.vendor.id}?tab=catalog`, ''],
    [`/vendors/${vendor.vendor.id}?tab=assets`, ''],
    [`/vendors/${vendor.vendor.id}?tab=attachments`, ''],
    [`/vendors/${vendor.vendor.id}?tab=history`, ''],
    [`/vendors/${vendor.vendor.id}?tab=contracts`, ''],
    [`/vendors/${vendor.vendor.id}?tab=orders`, ''],
    [`/vendors/${vendor.vendor.id}?tab=scopes`, ''],
    ['/contracts', 'Contracts'],
    ['/contracts?q=nothing+matches+this', 'Contracts'],
    ['/contracts/new', 'New contract'],
    [`/contracts/${contract.contract.id}`, ''],
    [`/contracts/${contract.contract.id}?tab=covers`, ''],
    [`/contracts/${contract.contract.id}?tab=attachments`, ''],
    [`/contracts/${contract.contract.id}?tab=history`, ''],
    ['/orders', 'Orders'],
    ['/orders?q=nothing+matches+this', 'Orders'],
    ['/orders/new', 'New order'],
    ['/orders/new?from=running-low', 'Start orders'],
    [`/orders/${order.order.id}`, ''],
    [`/orders/${order.order.id}?tab=details`, ''],
    [`/orders/${order.order.id}?tab=attachments`, ''],
    [`/orders/${order.order.id}?tab=history`, ''],
    [`/orders/${order.order.id}/receive`, ''],
    ['/fields', 'Fields'],
    ['/templates', 'Label templates'],
    ['/templates/new', 'New template'],
    [`/templates/${template.id}/edit`, ''],
    [`/templates/${adaptive.template.id}/edit`, ''],
    ['/images', 'Images'],
    ['/icons', 'Icons'],
    ['/icons?tab=library', 'Icons'],
    ['/icons?tab=palette', 'Icons'],
    ['/icons?tab=states', 'Icons'],
    ['/icons?tab=settings', 'Icons'],
    ['/printers', 'Printers'],
    ['/displays', 'Displays'],
    ['/lasers', 'Lasers'],
    ['/notifications', 'Notifications'],
    ['/machines', 'Machines'],
    ['/relays', 'Relays'],
    ['/incoming-hooks', 'Incoming hooks'],
    ['/users', 'Users'],
    ['/roles', 'Access'],
    ['/tokens', 'API tokens'],
    ['/sign-in-settings', 'Sign-in'],
    ['/assistant-settings', 'Assistant'],
    [`/g/${guideSlug}`, ''],
    [`/assistant/guides/${guideSlug}/poster`, ''],
    ['/backups', 'Backups'],
    ['/installed-app', 'Installed app'],
    ['/packages', 'Import & export'],
    ['/loans', 'Loans'],
    ['/shopping', 'Shopping list'],
    ['/offline', 'Offline copy'],
    ['/flows', 'Flows'],
    ['/flows/new', 'New flow'],
    [`/flows/${flowSlug}/edit`, ''],
    [`/flows/${flowSlug}/poster`, ''],
    [`/f/${flowSlug}`, ''],
    [`/f/${askSlug}`, ''],
    [`/f/${kioskSlug}?search=${encodeURIComponent(asset.asset.asset.name)}`, ''],
    ['/spool', 'Print queue'],
    ['/relations', 'Link types'],
    ['/terms', 'Search terms'],
    ['/hooks', 'Hooks'],
    ['/reports', 'Reports'],
    ['/reports/new', 'New report'],
    ['/scan-templates/new', 'New scan template'],
    // A report, not a scan template, which another spec may have made and which sorts first.
    [`/reports/${reports.find((r: { kind: string }) => r.kind !== 'scan').id}`, ''],
    [`/reports/${charts.report.id}`, ''],
    ['/account', 'Your account'],
    ['/help/scanning', 'Scanning'],
    ['/help/spool', 'The print queue'],
    ['/help/hooks', 'Hooks'],
    ['/no-such-page', 'Page not found'],
  ];
}
