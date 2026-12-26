import { describe, expect, it } from 'vitest';
import { describeAssignment, describeHeld, describeKey, heldIn, narrowedOut, permissionGroups, permissions, scopable, setHeld } from './permissions';

describe('scoped permissions', () => {
  it('reads where a role holds a permission', () => {
    expect(heldIn(['assets.read', 'tools:assets.write'], 'assets.read')).toBe('all');
    expect(heldIn(['assets.read', 'tools:assets.write', 'default:assets.write'], 'assets.write')).toEqual(['tools', 'default']);
    expect(heldIn(['assets.read'], 'assets.delete')).toEqual([]);
  });

  it('replaces where a role holds a permission, leaving the rest', () => {
    const keys = ['assets.read', 'tools:assets.write', 'labels.print'] as const;
    expect(setHeld(keys, 'assets.write', 'all')).toEqual(['assets.read', 'labels.print', 'assets.write']);
    expect(setHeld(keys, 'assets.write', ['kitchen'])).toEqual(['assets.read', 'labels.print', 'kitchen:assets.write']);
    expect(setHeld(keys, 'assets.read', [])).toEqual(['tools:assets.write', 'labels.print']);
  });

  it('describes keys in words', () => {
    expect(describeKey('assets.read')).toBe('Read assets');
    expect(describeKey('tools:assets.write')).toBe('Edit assets in tools');
    expect(describeKey('mystery.key')).toBe('mystery.key');
  });
});

describe('permissions', () => {
  it('lists managing vendors among the catalog’s, in words', () => {
    const keys = permissions.map((p) => p.key);
    expect(keys.indexOf('vendors.manage')).toBe(keys.indexOf('categories.manage') + 1);
    expect(describeKey('workshop:vendors.manage')).toBe('Manage vendors in workshop');
  });
});

describe('permissionGroups', () => {
  it('puts every permission in exactly one group, and nothing else', () => {
    const grouped = permissionGroups.flatMap((g) => g.keys);
    expect([...grouped].sort()).toEqual(permissions.map((p) => p.key).sort());
    expect(new Set(grouped).size).toBe(grouped.length);
  });
});

describe('describeHeld', () => {
  it('says what someone may do in words, and where when only in some scopes', () => {
    expect(describeHeld(['assets.borrow', 'public:assets.read', 'tools:assets.read', 'users.manage'])).toEqual([
      { label: 'Read assets', description: expect.stringContaining('See assets'), where: ['public', 'tools'] },
      { label: 'Borrow', description: expect.stringContaining('Check lendable'), where: [] },
      { label: 'Manage users', description: expect.stringContaining('Create and archive'), where: [] },
    ]);
  });
});

// The same table as the server's TestNarrow (internal/rbac).
describe('narrowedOut', () => {
  const role = ['assets.read', 'tools:assets.write', 'kitchen:assets.write', 'users.manage', 'settings.manage'];
  it('leaves nothing out of a role in every scope', () => {
    expect(narrowedOut(role, [])).toEqual([]);
  });
  it('leaves out what is not scopable, and what the role holds only elsewhere', () => {
    expect(narrowedOut(role, ['tools'])).toEqual(['settings.manage', 'users.manage']);
    expect(narrowedOut(role, ['tools', 'workshop'])).toEqual(['settings.manage', 'users.manage']);
    expect(narrowedOut(role, ['workshop'])).toEqual(['assets.write', 'settings.manage', 'users.manage']);
  });
  it('keeps managing vendors in the scopes named, as vendors are in scopes', () => {
    expect(scopable).toContain('vendors.manage');
    expect(narrowedOut(['vendors.manage', 'icons.manage'], ['tools'])).toEqual(['icons.manage']);
    expect(narrowedOut(['kitchen:vendors.manage'], ['tools'])).toEqual(['vendors.manage']);
  });
  it('keeps writing and moderating comments in the scopes named, as comments are on things in scopes', () => {
    expect(scopable).toEqual(expect.arrayContaining(['comments.write', 'comments.moderate']));
    expect(narrowedOut(['comments.write', 'comments.moderate'], ['tools'])).toEqual([]);
    expect(describeKey('workshop:comments.moderate')).toBe('Moderate comments in workshop');
  });
  it('describes a role as held', () => {
    expect(describeAssignment('Editor', [])).toBe('Editor');
    expect(describeAssignment('Editor', ['tools', 'kitchen'])).toBe('Editor in tools, kitchen');
  });
});
