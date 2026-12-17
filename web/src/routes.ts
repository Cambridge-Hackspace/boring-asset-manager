// The app's pages, in navigation order. Entries with a nav label appear in
// the main navigation for users holding one of their permissions, under
// their group if they have one (lib/nav.ts).

import type { Component } from 'svelte';
import type { Permission } from './lib/models';
import type { NavGroup } from './lib/nav';
import Home from './views/Home.svelte';
import AssetsPage from './views/assets/AssetsPage.svelte';
import AssetPage from './views/assets/AssetPage.svelte';
import ScenePage from './views/assets/ScenePage.svelte';
import GraphPage from './views/assets/GraphPage.svelte';
import AssetForm from './views/assets/AssetForm.svelte';
import ImportPage from './views/assets/ImportPage.svelte';
import CategoriesPage from './views/categories/CategoriesPage.svelte';
import CategoryPage from './views/categories/CategoryPage.svelte';
import VendorsPage from './views/vendors/VendorsPage.svelte';
import VendorPage from './views/vendors/VendorPage.svelte';
import ContractsPage from './views/contracts/ContractsPage.svelte';
import ContractPage from './views/contracts/ContractPage.svelte';
import OrdersPage from './views/orders/OrdersPage.svelte';
import OrderPage from './views/orders/OrderPage.svelte';
import ReceivePage from './views/orders/ReceivePage.svelte';
import FieldsPage from './views/fields/FieldsPage.svelte';
import TemplatesPage from './views/templates/TemplatesPage.svelte';
import TemplateEditor from './views/templates/TemplateEditor.svelte';
import ImagesPage from './views/admin/ImagesPage.svelte';
import PrintersPage from './views/admin/PrintersPage.svelte';
import DisplaysPage from './views/admin/DisplaysPage.svelte';
import LasersPage from './views/lasers/LasersPage.svelte';
import UsersPage from './views/admin/UsersPage.svelte';
import RolesPage from './views/admin/RolesPage.svelte';
import TokensPage from './views/admin/TokensPage.svelte';
import IncomingHooksPage from './views/admin/IncomingHooksPage.svelte';
import ReportsPage from './views/reports/ReportsPage.svelte';
import ReportView from './views/reports/ReportView.svelte';
import ReportEditor from './views/reports/ReportEditor.svelte';
import ScanTemplateEditor from './views/reports/ScanTemplateEditor.svelte';
import NotificationsPage from './views/admin/NotificationsPage.svelte';
import MachinesPage from './views/admin/MachinesPage.svelte';
import RelaysPage from './views/admin/RelaysPage.svelte';
import SignInPage from './views/admin/SignInPage.svelte';
import BackupsPage from './views/admin/BackupsPage.svelte';
import InstalledAppPage from './views/admin/InstalledAppPage.svelte';
import PackagesPage from './views/packages/PackagesPage.svelte';
import AccountPage from './views/AccountPage.svelte';
import OAuthConsentPage from './views/OAuthConsentPage.svelte';
import LoansPage from './views/LoansPage.svelte';
import ShoppingListPage from './views/ShoppingListPage.svelte';
import OfflineCopyPage from './views/OfflineCopyPage.svelte';
import SpoolPage from './views/SpoolPage.svelte';
import ScanPage from './views/ScanPage.svelte';
import ScanLookupPage from './views/ScanLookupPage.svelte';
import HelpPage from './views/HelpPage.svelte';
import RelationsPage from './views/RelationsPage.svelte';
import TermsPage from './views/TermsPage.svelte';
import HooksPage from './views/HooksPage.svelte';
import IconsPage from './views/icons/IconsPage.svelte';
import FlowsPage from './views/flows/FlowsPage.svelte';
import FlowPage from './views/flows/FlowPage.svelte';
import FlowEditor from './views/flows/FlowEditor.svelte';
import FlowPosterPage from './views/flows/FlowPosterPage.svelte';
import AssistantPage from './views/admin/AssistantPage.svelte';
import GuidePage from './views/assistant/GuidePage.svelte';
import GuidePosterPage from './views/assistant/GuidePosterPage.svelte';

export interface Route {
  pattern: string;
  component: Component<{ params: Record<string, string> }>;
  title: string;
  /** Any one of these lets the user open the page; none means any user. */
  permissions?: Permission[];
  /** The label in the main navigation, if the page is listed there. */
  nav?: string;
  /** The navigation group it is listed under; none puts it on its own. */
  group?: NavGroup;
  /** Signed-out visitors may open it too, when the public role allows (docs/access.md). */
  public?: boolean;
  /** Signed out, a kiosk's page: no navigation, help or footer, only signing in (#397). */
  kiosk?: boolean;
  /** A workspace, such as the template editor: the whole window below the header, and no footer. */
  workspace?: boolean;
  /** It works from the offline copy, opened with no connection (docs/installing.md#offline). */
  offline?: boolean;
}

export const routes: Route[] = [
  { pattern: '/', component: Home, title: '首页' },
  { pattern: '/assets', component: AssetsPage, title: '资产', permissions: ['assets.read'], nav: '资产' },
  { pattern: '/assets/new', component: AssetForm, title: '新建资产', permissions: ['assets.write'] },
  { pattern: '/assets/import', component: ImportPage, title: '导入资产', permissions: ['assets.write'] },
  { pattern: '/assets/graph', component: GraphPage, title: '关系图', permissions: ['assets.read'] },
  { pattern: '/assets/:id', component: AssetPage, title: '资产', permissions: ['assets.read'], public: true },
  { pattern: '/scan', component: ScanLookupPage, title: '扫码', permissions: ['assets.scan'], nav: '扫码', public: true, offline: true },
  { pattern: '/scan/:code', component: ScanPage, title: '扫码', permissions: ['assets.scan'], public: true, offline: true },
  { pattern: '/assets/:id/scene', component: ScenePage, title: '场景', permissions: ['assets.read'], public: true },
  { pattern: '/assets/:id/edit', component: AssetForm, title: '编辑资产', permissions: ['assets.write'] },
  { pattern: '/flows', component: FlowsPage, title: '流程', permissions: ['flows.run', 'flows.manage'], nav: '流程' },
  { pattern: '/flows/new', component: FlowEditor, title: '新建流程', permissions: ['flows.manage'] },
  { pattern: '/flows/:slug/edit', component: FlowEditor, title: '编辑流程', permissions: ['flows.manage'] },
  { pattern: '/flows/:slug/poster', component: FlowPosterPage, title: '流程海报', permissions: ['flows.manage', 'flows.run'] },
  // A flow that only searches is open to signed-out visitors where it is public (#397).
  { pattern: '/f/:slug', component: FlowPage, title: '流程', permissions: ['flows.run', 'flows.manage', 'assets.read'], public: true, kiosk: true },
  { pattern: '/loans', component: LoansPage, title: '借还', permissions: ['assets.track'], nav: '借还' },
  // The installed app's Shopping list shortcut (docs/installing.md#shortcuts).
  { pattern: '/shopping', component: ShoppingListPage, title: '购物清单', permissions: ['assets.read'], offline: true },
  // The copy kept to use offline: finding things in it, and keeping it.
  { pattern: '/offline', component: OfflineCopyPage, title: '离线副本', permissions: ['assets.read'], offline: true },
  { pattern: '/spool', component: SpoolPage, title: '打印队列', permissions: ['labels.print'], nav: '打印队列' },
  { pattern: '/reports', component: ReportsPage, title: '报表', permissions: ['assets.read'], nav: '报表' },
  { pattern: '/reports/new', component: ReportEditor, title: '新建报表', permissions: ['reports.manage'] },
  { pattern: '/reports/:id', component: ReportView, title: '报表', permissions: ['assets.read'] },
  { pattern: '/reports/:id/edit', component: ReportEditor, title: '编辑报表', permissions: ['reports.manage'] },
  { pattern: '/scan-templates/new', component: ScanTemplateEditor, title: '新建扫码模板', permissions: ['reports.manage'] },
  { pattern: '/scan-templates/:id/edit', component: ScanTemplateEditor, title: '编辑扫码模板', permissions: ['reports.manage'] },
  { pattern: '/categories', component: CategoriesPage, title: '分类', permissions: ['assets.read'], nav: '分类', group: 'Catalog' },
  { pattern: '/categories/new', component: CategoryPage, title: '新建分类', permissions: ['categories.manage'] },
  { pattern: '/categories/:id', component: CategoryPage, title: '分类', permissions: ['assets.read'] },
  { pattern: '/vendors', component: VendorsPage, title: '供应商', permissions: ['assets.read'], nav: '供应商', group: 'Catalog' },
  { pattern: '/vendors/new', component: VendorPage, title: '新建供应商', permissions: ['vendors.manage'] },
  { pattern: '/vendors/:id', component: VendorPage, title: '供应商', permissions: ['assets.read'] },
  { pattern: '/contracts', component: ContractsPage, title: '合同', permissions: ['assets.read'], nav: '合同', group: 'Catalog' },
  { pattern: '/contracts/new', component: ContractPage, title: '新建合同', permissions: ['vendors.manage'] },
  { pattern: '/contracts/:id', component: ContractPage, title: '合同', permissions: ['assets.read'] },
  { pattern: '/orders', component: OrdersPage, title: '采购单', permissions: ['assets.read'], nav: '采购单', group: 'Catalog' },
  { pattern: '/orders/new', component: OrderPage, title: '新建采购单', permissions: ['vendors.manage'] },
  { pattern: '/orders/:id', component: OrderPage, title: '采购单', permissions: ['assets.read'] },
  { pattern: '/orders/:id/receive', component: ReceivePage, title: '采购单收货', permissions: ['assets.read'] },
  { pattern: '/fields', component: FieldsPage, title: '字段', permissions: ['categories.manage'], nav: '字段', group: 'Catalog' },
  { pattern: '/relations', component: RelationsPage, title: '关联类型', permissions: ['categories.manage'], nav: '关联类型', group: 'Catalog' },
  { pattern: '/terms', component: TermsPage, title: '搜索词', permissions: ['terms.manage'], nav: '搜索词', group: 'Catalog' },
  { pattern: '/hooks', component: HooksPage, title: '钩子', permissions: ['categories.manage'], nav: '钩子', group: 'Catalog' },
  { pattern: '/icons', component: IconsPage, title: '图标', permissions: ['categories.manage', 'icons.manage'], nav: '图标', group: 'Catalog' },
  { pattern: '/templates', component: TemplatesPage, title: '标签模板', permissions: ['templates.manage'], nav: '标签模板', group: 'Labels' },
  { pattern: '/templates/new', component: TemplateEditor, title: '新建标签模板', permissions: ['templates.manage'], workspace: true },
  { pattern: '/templates/:id/edit', component: TemplateEditor, title: '编辑标签模板', permissions: ['templates.manage'], workspace: true },
  { pattern: '/images', component: ImagesPage, title: '图片', permissions: ['templates.manage'], nav: '图片', group: 'Labels' },
  { pattern: '/printers', component: PrintersPage, title: '打印机', permissions: ['settings.manage', 'labels.print'], nav: '打印机', group: 'Labels' },
  { pattern: '/displays', component: DisplaysPage, title: '显示屏', permissions: ['settings.manage', 'labels.print'], nav: '显示屏', group: 'Labels' },
  { pattern: '/lasers', component: LasersPage, title: '激光机', permissions: ['settings.manage', 'labels.print'], nav: '激光机', group: 'Labels' },
  { pattern: '/users', component: UsersPage, title: '用户', permissions: ['users.manage'], nav: '用户', group: 'Admin' },
  { pattern: '/roles', component: RolesPage, title: '角色', permissions: ['users.manage'], nav: '角色', group: 'Admin' },
  { pattern: '/tokens', component: TokensPage, title: 'API 令牌', permissions: ['users.manage'], nav: 'API 令牌', group: 'Admin' },
  { pattern: '/notifications', component: NotificationsPage, title: '通知', permissions: ['settings.manage'], nav: '通知', group: 'Admin' },
  { pattern: '/machines', component: MachinesPage, title: '机器', permissions: ['settings.manage'], nav: '机器', group: 'Admin' },
  { pattern: '/relays', component: RelaysPage, title: '中继', permissions: ['settings.manage'], nav: '中继', group: 'Admin' },
  { pattern: '/incoming-hooks', component: IncomingHooksPage, title: '入站钩子', permissions: ['settings.manage'], nav: '入站钩子', group: 'Admin' },
  { pattern: '/sign-in-settings', component: SignInPage, title: '登录设置', permissions: ['settings.manage'], nav: '登录设置', group: 'Admin' },
  { pattern: '/assistant-settings', component: AssistantPage, title: '助手', permissions: ['settings.manage'], nav: '助手', group: 'Admin' },
  { pattern: '/assistant/guides/:slug/poster', component: GuidePosterPage, title: '指南海报', permissions: ['settings.manage', 'assistant.use'] },
  { pattern: '/g/:slug', component: GuidePage, title: '指南', permissions: ['assistant.use', 'settings.manage'] },
  { pattern: '/backups', component: BackupsPage, title: '备份', permissions: ['settings.manage'], nav: '备份', group: 'Admin' },
  { pattern: '/installed-app', component: InstalledAppPage, title: '已安装应用', permissions: ['settings.manage'], nav: '已安装应用', group: 'Admin' },
  { pattern: '/packages', component: PackagesPage, title: '导入与导出', permissions: ['settings.manage'], nav: '导入与导出', group: 'Admin' },
  { pattern: '/account', component: AccountPage, title: '我的账号' },
  { pattern: '/oauth/consent', component: OAuthConsentPage, title: '连接助手' },
  // Help is for everyone, signed in or not (docs/architecture.md).
  { pattern: '/help', component: HelpPage, title: '帮助', public: true, offline: true },
  { pattern: '/help/:topic', component: HelpPage, title: '帮助', public: true, offline: true },
];

// Pages that moved, from the address they had to the one they have: only
// a bookmark is at stake, so the old address goes to the new one.
export const moved: Record<string, string> = {
  // Actions became hooks (#173).
  '/actions': '/hooks',
  '/help/actions': '/help/hooks',
};

/** Where a page that moved is now, or null for any other path. */
export function movedTo(path: string): string | null {
  return moved[path.length > 1 ? path.replace(/\/+$/, '') : path] ?? null;
}
