import { describe, expect, it } from 'vitest';
import type { Permission } from './models';
import { currentGroup, isCurrent, navSections } from './nav';
import { movedTo, routes } from '../routes';

const holding =
  (...held: Permission[]) =>
  (...p: Permission[]) =>
    p.some((x) => held.includes(x));

const labels = (held: Permission[]) =>
  navSections(routes, holding(...held)).map((s) => [s.group ?? '', s.links.map((l) => l.label)]);

describe('navSections', () => {
  it('lists everyday pages on their own, then each group', () => {
    const all: Permission[] = [
      'assets.read', 'assets.scan', 'assets.track', 'labels.print', 'categories.manage', 'templates.manage', 'settings.manage', 'users.manage',
    ];
    expect(labels(all)).toEqual([
      ['', ['Assets', 'Scan', 'Loans', 'Print queue', 'Reports']],
      ['Catalog', ['Categories', 'Vendors', 'Contracts', 'Orders', 'Fields', 'Link types', 'Hooks', 'Icons']],
      ['Labels', ['Templates', 'Images', 'Printers', 'Displays', 'Lasers']],
      ['Admin', ['Users', 'Access', 'API tokens', 'Notifications', 'Machines', 'Relays', 'Incoming hooks', 'Sign-in', 'Assistant', 'Backups', 'Installed app', 'Import & export']],
    ]);
  });

  it('shows only the pages someone can open, and drops empty groups', () => {
    expect(labels(['assets.read'])).toEqual([
      ['', ['Assets', 'Reports']],
      ['Catalog', ['Categories', 'Vendors', 'Contracts', 'Orders']],
    ]);
    expect(labels(['labels.print'])).toEqual([
      ['', ['Print queue']],
      ['Labels', ['Printers', 'Displays', 'Lasers']],
    ]);
    expect(labels([])).toEqual([]);
  });

  it('offers one who gives roles in an area the Users page alone among the admin pages (#443)', () => {
    expect(labels(['roles.give'])).toEqual([['Admin', ['Users']]]);
  });

  it('lists every navigation page in a known group or on its own', () => {
    for (const r of routes.filter((r) => r.nav)) expect(['Catalog', 'Labels', 'Admin', undefined]).toContain(r.group);
  });
});

describe('currentGroup', () => {
  const sections = navSections(routes, () => true);
  it('finds the group a page, or a page within it, belongs to', () => {
    expect(currentGroup(sections, '/roles')?.group).toBe('Admin');
    expect(currentGroup(sections, '/categories/c1/edit')?.group).toBe('Catalog');
    expect(currentGroup(sections, '/printers')?.group).toBe('Labels');
  });
  it('finds none for an everyday page or home', () => {
    expect(currentGroup(sections, '/assets')).toBeUndefined();
    expect(currentGroup(sections, '/')).toBeUndefined();
  });
});

describe('isCurrent', () => {
  it('matches a page and the pages within it', () => {
    expect(isCurrent('/assets', '/assets')).toBe(true);
    expect(isCurrent('/assets', '/assets/a1/edit')).toBe(true);
    expect(isCurrent('/assets', '/assetsx')).toBe(false);
    expect(isCurrent('/', '/assets')).toBe(false);
    expect(isCurrent('/', '/')).toBe(true);
  });
});

describe('movedTo', () => {
  it('sends the addresses pages had to where they are now', () => {
    expect(movedTo('/actions')).toBe('/hooks');
    expect(movedTo('/actions/')).toBe('/hooks');
    expect(movedTo('/help/actions')).toBe('/help/hooks');
    expect(movedTo('/hooks')).toBeNull();
    expect(movedTo('/')).toBeNull();
  });

  it('sends them to pages that exist', () => {
    for (const p of ['/actions', '/help/actions']) {
      const to = movedTo(p)!;
      expect(routes.some((r) => r.pattern === to || (r.pattern === '/help/:topic' && to.startsWith('/help/')))).toBe(true);
    }
  });
});
