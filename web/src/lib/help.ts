// The user help (docs/architecture.md): Markdown topics bundled with the app, and
// which topic each page's Help link opens. The topics live in
// internal/help/topics, where the Go server embeds them too, for assistants.

const sources = import.meta.glob('../../../internal/help/topics/*.md', { query: '?raw', import: 'default', eager: true }) as Record<
  string,
  string
>;

export interface HelpTopic {
  slug: string;
  title: string;
  /** The topic's Markdown, without its title. */
  body: string;
}

/** The order the help index lists topics in. */
const order = ['start', 'assets', 'stock', 'loans', 'categories', 'vendors', 'contracts', 'orders', 'review', 'comments', 'icons', 'links', 'terms', 'import', 'labels', 'spool', 'rfid', 'displays', 'lasers', 'scanning', 'nfc', 'install', 'flows', 'hooks', 'reports', 'people', 'notifications', 'machines', 'relays', 'account', 'assistants'];

export const helpTopics: HelpTopic[] = Object.entries(sources)
  .map(([file, text]) => {
    const slug = file.replace(/^.*\/([^/]+)\.md$/, '$1');
    const [first, ...rest] = text.replace(/\r\n/g, '\n').split('\n');
    return { slug, title: (first ?? '').replace(/^#\s*/, '').trim(), body: rest.join('\n') };
  })
  .sort((a, b) => order.indexOf(a.slug) - order.indexOf(b.slug));

export function helpTopic(slug: string): HelpTopic | undefined {
  return helpTopics.find((t) => t.slug === slug);
}

/** Which topic a page's Help link opens, by its path. */
export function helpFor(path: string): string {
  const rules: [RegExp, string][] = [
    [/^\/assets\/import/, 'import'],
    [/^\/assets\/graph$/, 'links'],
    [/^\/assets/, 'assets'],
    [/^\/(scan|scan-templates)(\/|$)/, 'scanning'],
    [/^\/installed-app$/, 'install'],
    [/^\/shopping$/, 'stock'],
    [/^\/offline$/, 'install'],
    [/^\/(flows|f)(\/|$)/, 'flows'],
    [/^\/reports/, 'reports'],
    [/^\/loans/, 'loans'],
    [/^\/spool/, 'spool'],
    [/^\/displays/, 'displays'],
    [/^\/lasers/, 'lasers'],
    [/^\/hooks/, 'hooks'],
    [/^\/icons/, 'icons'],
    [/^\/(categories|fields)/, 'categories'],
    [/^\/vendors/, 'vendors'],
    [/^\/contracts/, 'contracts'],
    [/^\/orders/, 'orders'],
    [/^\/relations/, 'links'],
    [/^\/terms/, 'terms'],
    [/^\/(templates|images|printers)/, 'labels'],
    [/^\/notifications/, 'notifications'],
    [/^\/machines/, 'machines'],
    [/^\/relays/, 'relays'],
    [/^\/(users|roles|tokens)/, 'people'],
    [/^\/oauth/, 'assistants'],
    [/^\/(assistant-settings|assistant|g)(\/|$)/, 'assistants'],
    [/^\/account/, 'account'],
  ];
  return rules.find(([re]) => re.test(path))?.[1] ?? 'start';
}
