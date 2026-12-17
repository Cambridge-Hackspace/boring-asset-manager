// What each permission allows, in the order role forms list them.

import type { Permission, PermissionKey } from './models';

export const permissions: { key: Permission; label: string; description: string }[] = [
  { key: 'assets.read', label: '查看资产', description: '查看资产、分类、供应商、字段、历史记录和标签模板。' },
  { key: 'assets.scan', label: '扫描代码', description: '通过代码查找资产，并查看它们的扫描页面。' },
  { key: 'assets.track', label: '查看经手人', description: '按姓名查看谁借用了资产、谁更改了它们，并查看借还列表。' },
  { key: 'purchases.read', label: '查看价格', description: '查看资产费用：价格、订单号和发票。' },
  { key: 'stock.record', label: '记录库存', description: '使用和补充库存数量，并标记库存不足或已补货。' },
  { key: 'assets.report', label: '报告问题', description: '将资产报告为需要维护或已停用。' },
  { key: 'assets.hook', label: '触发钩子', description: '触发分类为资产提供的钩子，例如 Identify。' },
  { key: 'assets.borrow', label: '借用', description: '将可借出的资产借给自己，并办理归还。' },
  { key: 'assets.lend', label: '借出', description: '将可借出的资产借给任何人，并办理任何归还。' },
  { key: 'assets.write', label: '编辑资产', description: '创建、编辑和导入资产，并将它们标记为恢复正常工作。' },
  { key: 'assets.delete', label: '归档资产', description: '归档和恢复资产。' },
  { key: 'assets.confirm', label: '确认资产', description: '确认使用审核状态的分类中的资产，并将它们添加为已确认。' },
  { key: 'assets.verify', label: '验证资产', description: '验证已确认的资产，或说明原因后将它们退回草稿。' },
  { key: 'labels.print', label: '打印标签', description: '将标签发送到打印机。' },
  { key: 'comments.write', label: '写评论', description: '对其可读的内容发表评论，可附加文件，并可在相应范围内编辑和删除自己的评论。' },
  { key: 'comments.moderate', label: '管理评论', description: '删除任何人的评论，范围限于评论所在内容的范围。' },
  { key: 'flows.run', label: '运行流程', description: '在分类的范围内运行引导页面，将物品归入分类或完成与分类相关的事项。' },
  { key: 'events.read', label: '接收实时事件', description: '通过实时连接在事件发生时接收它们，例如用灯光照亮抽屉的储物柜等设备。' },
  { key: 'searches.share', label: '分享已保存搜索', description: '将其保存的搜索分享给所有可查看资产的人。任何可查看资产的人都可以为自己保存搜索。' },
  { key: 'lasers.run', label: '启动激光', description: '以机器前操作者的身份启动激光任务，并在工件上描出轮廓。助手、流程和钩子永远无法执行此操作。' },
  { key: 'assistant.use', label: '使用助手', description: '管理员开启后，与页面旁的助手交谈；助手会以本人的身份和权限行事。' },
  { key: 'flows.manage', label: '管理流程', description: '创建和修改流程，但只能提供其本人权限范围内的操作。' },
  { key: 'categories.manage', label: '管理分类', description: '创建和编辑分类和字段，并绘制它们的图标。' },
  { key: 'vendors.manage', label: '管理供应商', description: '在其所属的范围内创建和编辑供应商、联系人和附件。' },
  { key: 'terms.manage', label: '管理搜索词', description: '添加、更改和移除搜索用来扩展查询的相关词，以及导入这些词；可本人操作或通过自己的助手完成。' },
  { key: 'icons.manage', label: '管理图标', description: '更改绘制每个图标所用的内容：共享图标库、调色板和图标设置。' },
  { key: 'templates.manage', label: '管理模板', description: '设计标签模板并上传其图片。' },
  { key: 'reports.manage', label: '管理报告', description: '创建、编辑和删除已保存的报告；任何可查看资产的人都可以运行它们。' },
  { key: 'settings.manage', label: '管理设置', description: '设置打印机和通知渠道。' },
  { key: 'people.add', label: '添加人员', description: '添加无账户人员，使其可在人员字段中选择；管理用户权限包含此权限。' },
  { key: 'users.manage', label: '管理用户', description: '创建和归档用户，并管理角色及其权限。' },
];

/** A permission's label, or its key if it is not one this app knows. */
export function permissionLabel(key: string): string {
  return permissions.find((p) => p.key === key)?.label ?? key;
}

/**
 * The permissions a role may hold in some scopes only: those acting on
 * assets, reviewing them, seeing what they cost, running flows, managing vendors, which
 * are in scopes as assets are, and writing and moderating comments, in
 * the scopes of what they are on.
 */
export const scopable: Permission[] = ['assets.read', 'assets.scan', 'assets.hook', 'events.read', 'assets.track', 'stock.record', 'assets.report', 'assets.borrow', 'assets.lend', 'assets.write', 'assets.delete', 'flows.run', 'vendors.manage', 'comments.write', 'comments.moderate', 'purchases.read', 'assets.confirm', 'assets.verify'];

/**
 * The permissions of a role that assigning it in these scopes only leaves
 * out entirely, as the server narrows it (docs/access.md): those not scopable,
 * and those the role holds only in other scopes. None when no scopes are
 * named, the role then holding everything it grants.
 */
export function narrowedOut(keys: readonly string[], scopes: readonly string[]): Permission[] {
  if (scopes.length === 0) return [];
  return permissions
    .map((p) => p.key)
    .filter((p) => {
      const where = heldIn(keys, p);
      if (where !== 'all' && where.length === 0) return false; // not held at all
      if (!scopable.includes(p)) return true;
      return where !== 'all' && !where.some((s) => scopes.includes(s));
    });
}

/** A role as held, in words: its name, and the scopes it is narrowed to, if any. */
export function describeAssignment(role: string, scopes: readonly string[]): string {
  return scopes.length ? `${role}（范围：${scopes.join('、')}）` : role;
}

/** The reserved scope of assets that no category puts in another. */
export const DEFAULT_SCOPE = 'default';

/** Where a role holds a permission: in every scope, in some, or nowhere (an empty list). */
export function heldIn(keys: readonly string[], p: Permission): 'all' | string[] {
  if (keys.includes(p)) return 'all';
  return keys.filter((k) => k.endsWith(':' + p)).map((k) => k.slice(0, -(p.length + 1)));
}

/** Keys with a permission held where given instead of where it was. */
export function setHeld(keys: readonly PermissionKey[], p: Permission, where: 'all' | string[]): PermissionKey[] {
  const rest = keys.filter((k) => k !== p && !k.endsWith(':' + p));
  if (where === 'all') return [...rest, p];
  return [...rest, ...where.map((s) => `${s}:${p}` as PermissionKey)];
}

/** A role's permission key in words, such as "Read assets in tools". */
export function describeKey(key: string): string {
  const at = key.indexOf(':');
  return at < 0 ? permissionLabel(key) : `${key.slice(0, at)} 中的${permissionLabel(key.slice(at + 1))}`;
}

/**
 * What someone may do, in words, for their account page: each permission
 * with what it allows, in the order role forms list them. One held in some
 * scopes only says where; the public scope's are those everyone has.
 */
export function describeHeld(keys: readonly string[]): { label: string; description: string; where: string[] }[] {
  return permissions
    .map((p) => {
      const where = heldIn(keys, p.key);
      return { label: p.label, description: p.description, where: where === 'all' ? [] : where, held: where === 'all' || where.length > 0 };
    })
    .filter((p) => p.held)
    .map(({ label, description, where }) => ({ label, description, where }));
}

/** What the public role, which everyone holds, may hold: looking, never changing. */
export const publicAllowed: Permission[] = ['assets.read', 'assets.scan', 'purchases.read'];
