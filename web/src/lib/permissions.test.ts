import { describe, expect, it } from 'vitest';
import { describeAssignment, describeHeld, describeKey, heldIn, narrowedOut, permissions, scopable, setHeld } from './permissions';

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
    expect(describeKey('assets.read')).toBe('查看资产');
    expect(describeKey('tools:assets.write')).toBe('tools 中的编辑资产');
    expect(describeKey('mystery.key')).toBe('mystery.key');
  });
});

describe('permissions', () => {
  it('lists managing vendors among the catalog’s, in words', () => {
    const keys = permissions.map((p) => p.key);
    expect(keys.indexOf('vendors.manage')).toBe(keys.indexOf('categories.manage') + 1);
    expect(describeKey('workshop:vendors.manage')).toBe('workshop 中的管理供应商');
  });
});

describe('describeHeld', () => {
  it('says what someone may do in words, and where when only in some scopes', () => {
    expect(describeHeld(['assets.borrow', 'public:assets.read', 'tools:assets.read', 'users.manage'])).toEqual([
      { label: '查看资产', description: expect.stringContaining('查看资产、分类'), where: ['public', 'tools'] },
      { label: '借用', description: expect.stringContaining('将可借出'), where: [] },
      { label: '管理用户', description: expect.stringContaining('创建和归档'), where: [] },
    ]);
  });
});

// The same table as the server's TestNarrow (internal/rbac).
describe('narrowedOut', () => {
  const role = ['assets.read', 'tools:assets.write', 'kitchen:assets.write', 'users.manage', 'labels.print'];
  it('leaves nothing out of a role in every scope', () => {
    expect(narrowedOut(role, [])).toEqual([]);
  });
  it('leaves out what is not scopable, and what the role holds only elsewhere', () => {
    expect(narrowedOut(role, ['tools'])).toEqual(['labels.print', 'users.manage']);
    expect(narrowedOut(role, ['tools', 'workshop'])).toEqual(['labels.print', 'users.manage']);
    expect(narrowedOut(role, ['workshop'])).toEqual(['assets.write', 'labels.print', 'users.manage']);
  });
  it('keeps managing vendors in the scopes named, as vendors are in scopes', () => {
    expect(scopable).toContain('vendors.manage');
    expect(narrowedOut(['vendors.manage', 'categories.manage'], ['tools'])).toEqual(['categories.manage']);
    expect(narrowedOut(['kitchen:vendors.manage'], ['tools'])).toEqual(['vendors.manage']);
  });
  it('keeps writing and moderating comments in the scopes named, as comments are on things in scopes', () => {
    expect(scopable).toEqual(expect.arrayContaining(['comments.write', 'comments.moderate']));
    expect(narrowedOut(['comments.write', 'comments.moderate'], ['tools'])).toEqual([]);
    expect(describeKey('workshop:comments.moderate')).toBe('workshop 中的管理评论');
  });
  it('describes a role as held', () => {
    expect(describeAssignment('Editor', [])).toBe('Editor');
    expect(describeAssignment('Editor', ['tools', 'kitchen'])).toBe('Editor（范围：tools、kitchen）');
  });
});
