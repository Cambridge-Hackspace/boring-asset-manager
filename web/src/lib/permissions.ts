// What each permission allows, in the order role forms list them.

import type { Permission, PermissionKey } from './models';

export const permissions: { key: Permission; label: string; description: string }[] = [
  { key: 'assets.read', label: 'Read assets', description: 'See assets, categories, vendors, fields, history and label templates.' },
  { key: 'assets.scan', label: 'Scan codes', description: 'Look assets up by their codes, and see their scan pages.' },
  { key: 'assets.track', label: 'See who', description: 'See who borrowed assets and who changed them, by name, and the loans list.' },
  { key: 'purchases.read', label: 'See prices', description: 'See what assets cost: their price, order number and invoice.' },
  { key: 'stock.record', label: 'Record stock', description: 'Use and restock quantities, and mark things running low or restocked.' },
  { key: 'assets.report', label: 'Report problems', description: 'Report an asset as needing maintenance or out of service.' },
  { key: 'assets.hook', label: 'Trigger hooks', description: 'Trigger the hooks categories offer on assets, such as Identify.' },
  { key: 'assets.borrow', label: 'Borrow', description: 'Check lendable assets out to themselves, and back in.' },
  { key: 'assets.lend', label: 'Lend', description: 'Check lendable assets out to anyone, and any loan back in.' },
  { key: 'assets.write', label: 'Edit assets', description: 'Create, edit and import assets, and mark them working again.' },
  { key: 'assets.delete', label: 'Archive assets', description: 'Archive and restore assets.' },
  { key: 'assets.confirm', label: 'Confirm assets', description: 'Confirm assets in categories that use review states, and add them as confirmed.' },
  { key: 'assets.verify', label: 'Verify assets', description: 'Verify confirmed assets, or return them to draft saying why.' },
  { key: 'labels.print', label: 'Print labels', description: 'Send labels to printers.' },
  { key: 'comments.write', label: 'Write comments', description: 'Comment on what they may read, attaching files, and edit and delete their own, in its scopes.' },
  { key: 'comments.moderate', label: 'Moderate comments', description: 'Delete anyone’s comments, in the scopes of what they are on.' },
  { key: 'flows.run', label: 'Run flows', description: 'Run the guided pages that file things into categories or finish with them, in the scopes of their categories.' },
  { key: 'events.read', label: 'Receive events live', description: 'Be sent events as they happen over a live connection, as devices such as a cabinet that lights drawers are.' },
  { key: 'searches.share', label: 'Share saved searches', description: 'Share a search they saved with everyone who can read assets. Anyone who can read assets saves searches for themselves.' },
  { key: 'lasers.run', label: 'Start lasers', description: 'Start a laser’s job, and trace its outline on the workpiece, as the person at the machine. Assistants, flows and hooks never can.' },
  { key: 'assistant.use', label: 'Use the assistant', description: 'Talk with the assistant beside the page, which acts as them, with their own permissions, once an admin turns it on.' },
  { key: 'flows.manage', label: 'Manage flows', description: 'Make and change flows, offering no more than they may do themselves.' },
  { key: 'categories.manage', label: 'Manage categories', description: 'Create and edit categories and fields, and draw their icons.' },
  { key: 'vendors.manage', label: 'Manage vendors', description: 'Create and edit vendors, their contacts and their attachments, in the scopes they are in.' },
  { key: 'terms.manage', label: 'Manage search terms', description: 'Add, change and remove the related terms search expands through, and imports of them, themselves or through their own assistant.' },
  { key: 'icons.manage', label: 'Manage icons', description: 'Change what every icon is drawn with: the shared icon library, the palette and the icon settings.' },
  { key: 'templates.manage', label: 'Manage templates', description: 'Design label templates and upload their images.' },
  { key: 'reports.manage', label: 'Manage reports', description: 'Create, edit and delete saved reports; anyone who reads assets can run them.' },
  { key: 'settings.manage', label: 'Manage settings', description: 'Set up printers and notification channels.' },
  { key: 'people.add', label: 'Add people', description: 'Add people without accounts, to name in person fields; managing users includes it.' },
  { key: 'roles.give', label: 'Give roles in an area', description: 'Give people roles in the scopes this is held in, and take those away: only roles holding what they may do there themselves. Accounts stay with whoever manages users.' },
  { key: 'users.manage', label: 'Manage users', description: 'Create and archive users, and manage roles and what they allow.' },
];

/**
 * The permissions in groups, for the access matrix's columns. Every
 * permission is in exactly one group; permissions.test.ts holds them to it.
 */
export const permissionGroups: { name: string; keys: Permission[] }[] = [
  { name: 'Assets', keys: ['assets.read', 'assets.scan', 'assets.track', 'assets.write', 'assets.delete', 'assets.report', 'assets.hook'] },
  { name: 'Stock and lending', keys: ['stock.record', 'assets.borrow', 'assets.lend'] },
  { name: 'Review', keys: ['assets.confirm', 'assets.verify'] },
  { name: 'Vendors and prices', keys: ['purchases.read', 'vendors.manage'] },
  { name: 'Comments', keys: ['comments.write', 'comments.moderate'] },
  { name: 'Labels and printing', keys: ['labels.print', 'templates.manage', 'lasers.run'] },
  { name: 'Flows, reports and search', keys: ['flows.run', 'flows.manage', 'reports.manage', 'searches.share', 'terms.manage', 'events.read'] },
  { name: 'Administration', keys: ['categories.manage', 'icons.manage', 'settings.manage', 'people.add', 'users.manage', 'roles.give', 'assistant.use'] },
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
export const scopable: Permission[] = ['assets.read', 'assets.scan', 'assets.hook', 'events.read', 'assets.track', 'stock.record', 'assets.report', 'assets.borrow', 'assets.lend', 'assets.write', 'assets.delete', 'flows.run', 'vendors.manage', 'comments.write', 'comments.moderate', 'purchases.read', 'assets.confirm', 'assets.verify', 'labels.print', 'categories.manage', 'templates.manage', 'flows.manage', 'reports.manage', 'searches.share', 'roles.give'];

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
  return scopes.length ? `${role} in ${scopes.join(', ')}` : role;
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
  return at < 0 ? permissionLabel(key) : `${permissionLabel(key.slice(at + 1))} in ${key.slice(0, at)}`;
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
