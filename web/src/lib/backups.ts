// Backups from the web, and replacing the instance with one (docs/backups.md).
// Checking and replacing take as long as the archive does, so each is a
// job, asked after until it is done.

import { request } from './api';

export type Kind = 'assets' | 'catalog' | 'labels' | 'reports' | 'icons' | 'flows' | 'people' | 'settings' | 'auth';

/** What each kind holds, and what replacing it does, in plain words. */
export const kinds: Record<Kind, { label: string; holds: string; replacing: string }> = {
  assets: {
    label: '资产',
    holds: '资产及其代码、字段值、链接、借用记录、附件（包括照片）、位置和历史记录',
    replacing: '资产将替换为备份中的版本：之后新增的资产会被移除，而被移除的资产会恢复。',
  },
  catalog: {
    label: '目录',
    holds: '分类及其附件、字段、钩子、链接类型和范围',
    replacing: '分类、字段和钩子将替换为备份中的版本；如果资产所属的分类在备份中不存在，这些资产将失去该分类。',
  },
  labels: {
    label: '标签',
    holds: '标签模板及其图片',
    replacing: '标签模板和图片将替换为备份中的版本。',
  },
  reports: { label: '报告', holds: '报告和扫描模板', replacing: '报告将替换为备份中的版本。' },
  icons: { label: '图标', holds: '图标库、调色板和分类图标', replacing: '图标将替换为备份中的版本，并重新构建。' },
  flows: { label: '流程', holds: '流程及其归档的内容', replacing: '流程将替换为备份中的版本。' },
  people: {
    label: '人员与角色',
    holds: '人员的姓名和电子邮件、角色以及谁拥有这些角色',
    replacing: '备份中的人员和角色将按备份时的状态恢复。不会移除任何人，密码会保留，也不会有人被登出。',
  },
  settings: {
    label: '设置',
    holds: '打印机、打印机池、标签纸、通知渠道以及实例的设置',
    replacing: '打印机、标签纸和通知渠道将替换为备份中的版本；通知渠道不会沿用备份中的密码。',
  },
  auth: {
    label: '身份验证',
    holds: '密码、会话和令牌',
    replacing: '无法通过网页进行：请在命令行使用 bam restore --replace。',
  },
};

export interface ArchiveHeader {
  format: string;
  bam_version: string;
  schema_version: number;
  created_at: string;
  dialect: string;
  kinds: Kind[];
  secrets: boolean;
  set: { id: string; part: number; parts?: number };
}

export interface CheckResult {
  header: ArchiveHeader;
  tables?: Record<string, number>;
  files: number;
  file_bytes: number;
  missing_files: number;
  parts: number;
  schema_current: boolean;
  instance_host: string;
  warnings: string[];
}

export interface ReplaceSummary {
  kinds: Kind[] | null;
  tables: Record<string, number>;
  files: number;
  file_bytes: number;
  already: number;
  unnamed: number;
  warnings: string[] | null;
  removed: Record<string, number> | null;
  lost: Record<string, number> | null;
}

export interface ReplaceResult {
  summary: ReplaceSummary | null;
  before_upload_id?: string;
}

interface Job<T> {
  id: string;
  done: boolean;
  error?: string;
  result?: T;
}

/** A job failed: its error, as the server said it. */
export class JobError extends Error {}

/** Starts a job and waits for it, asking after it every so often. */
export async function runJob<T>(path: string, body: unknown, opts: { sleep?: (ms: number) => Promise<void> } = {}): Promise<T> {
  const sleep = opts.sleep ?? ((ms: number) => new Promise<void>((r) => setTimeout(r, ms)));
  let job = await request<Job<T>>('POST', path, body);
  for (let wait = 250; !job.done; wait = Math.min(wait * 2, 3000)) {
    await sleep(wait);
    job = await request<Job<T>>('GET', `/backup/jobs/${encodeURIComponent(job.id)}`);
  }
  if (job.error) throw new JobError(job.error);
  return job.result as T;
}

/** The kinds a replace may choose from an archive: all it holds but authentication. */
export function replaceable(header: ArchiveHeader): Kind[] {
  return header.kinds.filter((k) => k !== 'auth');
}

/** Sums a map of counts. */
export function total(counts: Record<string, number> | null | undefined): number {
  return Object.values(counts ?? {}).reduce((a, b) => a + b, 0);
}
