// The main navigation, as the header and the home page show it: everyday
// pages on their own, the rest in groups.

import type { Permission } from './models';

/** The groups pages are listed under, in the order they appear. */
export const navGroups = ['Catalog', 'Labels', 'Admin'] as const;
export type NavGroup = (typeof navGroups)[number];

/** What each group is called on screen. The keys stay as they are: routes refer to them. */
export const navGroupLabels: Record<NavGroup, string> = {
  Catalog: '基础数据',
  Labels: '标签打印',
  Admin: '管理',
};

export function navGroupLabel(group: NavGroup): string {
  return navGroupLabels[group];
}

/** What navigation needs of a route. */
export interface NavRoute {
  pattern: string;
  nav?: string;
  group?: NavGroup;
  permissions?: Permission[];
}

export interface NavLink {
  href: string;
  label: string;
}

/** A run of pages on their own (no label), or a group of them. */
export interface NavSection {
  group?: NavGroup;
  links: NavLink[];
}

/**
 * The sections someone sees: the pages on their own first, then each group
 * that has a page they can open, in route order within each.
 */
export function navSections(routes: NavRoute[], canAny: (...permissions: Permission[]) => boolean): NavSection[] {
  const visible = routes.filter((r) => r.nav && (!r.permissions || canAny(...r.permissions)));
  const link = (r: NavRoute): NavLink => ({ href: r.pattern, label: r.nav! });
  const sections: NavSection[] = [];
  const alone = visible.filter((r) => !r.group).map(link);
  if (alone.length) sections.push({ links: alone });
  for (const group of navGroups) {
    const links = visible.filter((r) => r.group === group).map(link);
    if (links.length) sections.push({ group, links });
  }
  return sections;
}

/** The group holding the page at path, whose row of pages the header shows. */
export function currentGroup(sections: NavSection[], path: string): NavSection | undefined {
  return sections.find((s) => s.group && s.links.some((l) => isCurrent(l.href, path)));
}

/** Whether path is the page at href, or a page within it. */
export function isCurrent(href: string, path: string): boolean {
  return href === '/' ? path === '/' : path === href || path.startsWith(href + '/');
}
