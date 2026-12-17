// Editing flows (docs/flows.md): what each kind of step is called and starts
// as, and the checks the editor makes as you go. The server checks a flow
// again, fully, when it is saved.

import type { CodeSeries, Definition, FlowProblem, Progress, Question, Step, StepKind } from './flows';
import type { Field } from './models';

export const kindLabels: Record<StepKind, string> = {
  choose_category: '选择分类',
  form: '表单',
  set_fields: '设置字段',
  find: '查找',
  create: '创建',
  link: '关联',
  label: '标签',
  change: '变更',
  confirm: '确认',
  done: '完成',
  search: '搜索',
};

export const kindHelp: Record<StepKind, string> = {
  choose_category: '将流程的分类（全部或其中一部分）显示为按钮，或始终使用其中一个分类。',
  form: '提出自定义问题；后续步骤可以使用这些答案。',
  set_fields: '用答案或其他值设置字段：设置到“创建”之前的新资产上，或“查找”或“创建”之后找到或归档的资产上。',
  find: '查找已在此处的物品：按编号、搜索或从列表中选择。',
  create: '将新资产归档到所选分类，带上此前设置的字段；启用审核状态时，以草稿或已确认状态归档。',
  link: '将它关联到其他资产：由运行者查找到的资产，或是指定的资产，例如它所属的套件。',
  label: '打印其标签、加入打印队列，或在屏幕上显示。',
  change: '将其归档、设置其状态、借出或归还、移到某个位置或其他分类、触发钩子，或在启用审核状态时予以确认。',
  confirm: '说明接下来会发生什么，并请求确认是否继续。',
  done: '说明完成了什么，并为下一位用户提供“重新开始”。',
  search: '在流程的分类中搜索的搜索框，结果的显示方式与资产列表相同。',
};

/**
 * Whether a step is a screen that asks the person something, as the server
 * counts them for "step 2 of 3" (#166): not Done, and not one that does its
 * work as soon as it is reached.
 */
export function asks(step: Step): boolean {
  switch (step.kind) {
    case 'done':
    case 'label':
    case 'change':
    case 'set_fields':
      return false;
    case 'choose_category':
      return !step.fixed;
    case 'create':
      return step.location?.mode === 'scan';
    case 'link':
      return !!step.find;
    default:
      return true;
  }
}

/**
 * Where a step comes among the steps that ask something, as the editor
 * previews it: before any answer, so a step with a condition counts as if
 * it held. Null for a step that asks nothing.
 */
export function previewProgress(steps: readonly Step[], i: number): Progress | null {
  if (!steps[i] || !asks(steps[i])) return null;
  const asking = steps.filter(asks);
  return { step: asking.indexOf(steps[i]) + 1, of: asking.length };
}

/** The kinds an editor offers to add, in order: Done is always last, and comes with the flow. */
export const addableKinds: StepKind[] = ['choose_category', 'form', 'set_fields', 'find', 'create', 'link', 'label', 'change', 'confirm'];

const stepID = /^[a-z][a-z0-9_]{0,31}$/;
const questionKey = /^[a-z][a-z0-9_]{0,63}$/;

/** What a new step's ID is made from, by kind, as the server makes them (flows.NewStepID). */
const stepBases: Record<StepKind, string> = {
  choose_category: 'kind',
  form: 'form',
  set_fields: 'set',
  find: 'find',
  create: 'file',
  link: 'link',
  label: 'label',
  change: 'change',
  confirm: 'confirm',
  done: 'done',
  search: 'search',
};

/** An ID for a new step of a kind, unique among these. */
export function newStepID(kind: StepKind, steps: readonly Step[]): string {
  const base = stepBases[kind];
  const taken = new Set(steps.map((s) => s.id));
  if (!taken.has(base)) return base;
  for (let n = 2; ; n++) if (!taken.has(`${base}_${n}`)) return `${base}_${n}`;
}

/**
 * Steps each with an ID of its own (#171): those they have are kept, so
 * runs under way still match their answers to their steps, and any step
 * without one, or with one another step took first, is given a new one
 * from its kind. People never see or type them.
 */
export function withStepIDs(steps: readonly Step[]): Step[] {
  const kept = new Set<string>();
  const fine = steps.map((s) => {
    const ok = stepID.test(s.id) && !kept.has(s.id);
    if (ok) kept.add(s.id);
    return ok;
  });
  const out: Step[] = [];
  steps.forEach((s, i) => {
    if (fine[i]) return out.push(s);
    const id = newStepID(s.kind, [...steps.filter((_, j) => fine[j]), ...out]);
    kept.add(id);
    out.push({ ...s, id });
  });
  return out;
}

/** A new step of a kind, as it starts. */
export function newStep(kind: StepKind, steps: readonly Step[]): Step {
  const id = newStepID(kind, steps);
  switch (kind) {
    case 'form':
      return { id, kind, title: '关于它', questions: [{ key: 'name', label: '它是什么？', type: 'text', required: true }] };
    case 'set_fields':
      return { id, kind, fields: [] };
    case 'find':
      return { id, kind, title: '是哪一个？', find_by: ['scan', 'search', 'list'] };
    case 'create':
      return { id, kind, name: '{name}' };
    case 'link':
      return { id, kind, title: '它和什么配套？', required: true, find: { find_by: ['scan', 'search', 'list'] } };
    case 'label':
      return { id, kind, label: { mode: 'show' } };
    case 'change':
      return { id, kind, changes: [{ kind: 'archive' }] };
    case 'confirm':
      return { id, kind, title: '这样对吗？' };
    default:
      return { id, kind };
  }
}

/** Steps with a new one added before Done, which stays last. */
export function addStep(steps: readonly Step[], kind: StepKind): Step[] {
  const at = steps.length && steps[steps.length - 1]!.kind === 'done' ? steps.length - 1 : steps.length;
  const out = [...steps];
  out.splice(at, 0, newStep(kind, steps));
  return out;
}

/** Steps with one moved up (-1) or down (+1); Done does not move, nor does anything pass it. */
export function moveStep(steps: readonly Step[], i: number, by: -1 | 1): Step[] {
  const j = i + by;
  if (j < 0 || j >= steps.length || steps[i]!.kind === 'done' || steps[j]!.kind === 'done') return [...steps];
  const out = [...steps];
  [out[i], out[j]] = [out[j]!, out[i]!];
  return out;
}

/** What a Set fields step sets, by where it is: the new asset, the asset found or filed, or nothing. */
export type SetsOn = 'new' | 'found' | 'filed' | '';

/**
 * What the Set fields step at i sets, as the server decides: the new asset
 * the next Create files, when a Create comes after it before any Find; or
 * else the asset the nearest Find or Create before it found or filed.
 */
export function setsOn(steps: readonly Step[], i: number): SetsOn {
  for (const s of steps.slice(i + 1)) {
    if (s.kind === 'create') return 'new';
    if (s.kind === 'find') break;
  }
  for (let j = i - 1; j >= 0; j--) {
    if (steps[j]!.kind === 'find') return 'found';
    if (steps[j]!.kind === 'create') return 'filed';
  }
  return '';
}

/** What a Set fields step says it sets, by where it is. */
export const setsOnText: Record<SetsOn, string> = {
  new: '设置到新资产上，随归档生效',
  found: '设置到找到的资产上',
  filed: '设置到归档的资产上',
  '': '尚未设置到任何资产：请放在“创建”之前，或“查找”或“创建”之后',
};

/** Why an answer does not suit a question, as the server says it, or empty when it does. */
export function answerProblem(q: Question, answer: string): string {
  if (!answer) return '';
  switch (q.type) {
    case 'number':
      return answer.trim() === '' || Number.isNaN(Number(answer)) ? '必须是数字' : '';
    case 'date':
      return isDate(answer) ? '' : '必须是日期，例如 2026-10-30';
    case 'yes_no':
      return answer === 'yes' || answer === 'no' ? '' : '只能是“是”或“否”';
    case 'choice':
      return (q.options ?? []).some((o) => o.value === answer) ? '' : '必须是它的选项之一';
  }
  return '';
}

function isDate(s: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) return false;
  const d = new Date(`${s}T00:00:00Z`);
  return !Number.isNaN(d.getTime()) && d.toISOString().startsWith(s);
}

/** Why a fixed value does not suit a field, or empty when it does, as asset fields check them. */
export function fieldValueProblem(f: Field, value: string): string {
  if (!value) return '';
  switch (f.validation_type) {
    case 'number':
      return value.trim() === '' || Number.isNaN(Number(value)) ? '不是数字' : '';
    case 'date':
      return /^\d{4}-\d{2}-\d{2}/.test(value) && !Number.isNaN(new Date(value).getTime()) ? '' : '不是日期';
    case 'url':
      return /^[a-z][a-z0-9+.-]*:\/\/[^/\s]+/i.test(value) ? '' : '不是完整地址';
    case 'select':
      return (f.options?.choices ?? []).some((c) => c.value === value) ? '' : '不是它的选项之一';
  }
  return '';
}

/**
 * Why a Create cannot give the next code of a series, as far as the editor
 * can tell before the server is asked (generators.CheckSeries, which also
 * holds the example to its type's own rules): its type must run in
 * series, and its example must end in a number to count on from.
 */
export function codeSeriesProblem(code: CodeSeries): string {
  const like = code.like.trim();
  if (!code.type) return '请选择编号类型';
  if (code.type === 'nfc') return 'NFC 编号不能连续编号，所以没有下一个编号';
  if (!like) return '请给出序列的示例，例如 WM-0001';
  if (!/[0-9]$/.test(like)) return `“${like}”不以数字结尾，所以无法续号`;
  return '';
}

/** The values a template names, in order. A date counted from today, {today+3m}, names today. */
export function references(template: string | undefined): string[] {
  return [...(template ?? '').matchAll(/\{([a-z][a-z0-9_]*)(?:[+-][0-9]+[dwmy])?\}/g)].map((m) => m[1]!);
}

/** How a date counted from today is written, for messages (flows.Period). */
export const period = '一个正负号、一个整数和 d、w、m 或 y，例如 {today+3m}';

/**
 * The day a period from day, as the server counts it (flows.Shift):
 * "2026-11-30" and "+3m" give "2027-02-28". Months and years keep the day
 * of the month, or take the last day of a month too short to have it.
 * Empty when day is not a date or the period does not read.
 */
export function shift(day: string, by: string): string {
  const d = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  const m = /^([+-])([0-9]+)([dwmy])$/.exec(by);
  if (!d || !m || !isDate(day)) return '';
  const n = Number(m[2]) * (m[1] === '-' ? -1 : 1);
  if (!Number.isSafeInteger(n) || Math.abs(n) > 100000) return '';
  const [y, mo, dd] = [Number(d[1]), Number(d[2]) - 1, Number(d[3])];
  let out: Date;
  if (m[3] === 'd' || m[3] === 'w') {
    out = new Date(Date.UTC(y, mo, dd + (m[3] === 'w' ? 7 * n : n)));
  } else {
    const first = new Date(Date.UTC(y, mo + (m[3] === 'y' ? 12 * n : n), 1));
    const last = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate();
    out = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth(), Math.min(dd, last)));
  }
  const year = out.getUTCFullYear();
  if (Number.isNaN(out.getTime()) || year < 1 || year > 9999) return '';
  return `${String(year).padStart(4, '0')}-${String(out.getUTCMonth() + 1).padStart(2, '0')}-${String(out.getUTCDate()).padStart(2, '0')}`;
}

/**
 * What is wrong with each date a template counts, as saving says it
 * (flows.PeriodProblems): one counted from anything but today, and one
 * whose period does not read.
 */
export function periodProblems(template: string | undefined): string[] {
  const out: string[] = [];
  for (const m of (template ?? '').matchAll(/\{([a-z][a-z0-9_]*)[ \t]*([+-][^{}]*)\}/g)) {
    if (m[1] !== 'today') out.push(`{${m[1]}${m[2]}} 不能从 {${m[1]}} 起算，只有 {today} 可以起算`);
    else if (!shift('2000-01-01', m[2]!)) out.push(`{today${m[2]}} 不是从今天起算的日期：从今天起算的写法应为${period}`);
  }
  return out;
}

/** Whether a template is one date counted from today and nothing else (flows.OnlyPeriod). */
export function onlyPeriod(template: string | undefined): boolean {
  return /^\{today[+-][0-9]+[dwmy]\}$/.test(template ?? '');
}

/** Stands for a date counted from today where a fixed value is checked (flows.periodSample). */
const periodSample = '2026-01-31';

/** Today, as 2026-10-30, where the editor is. */
function todayHere(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/**
 * What a value is compared with in a step's Only when: one of a list (a
 * category, a choice question's choices, a choice field's, yes or no), a
 * date, or text.
 */
export type ValueInput = { kind: 'category' } | { kind: 'choices'; options: { value: string; label: string }[] } | { kind: 'date' } | { kind: 'text' };

/**
 * A value a step can name in its templates and its Only when, as {key}:
 * what it is, which step sets it ("Form: About it") or "Every run", and,
 * when every step that sets it is shown only when something holds, that
 * it is empty when those are skipped.
 */
export interface AvailableValue {
  key: string;
  label: string;
  from: string;
  note?: string;
  input: ValueInput;
}

/** A field as valuesBefore needs it. */
export type ValueField = Pick<Field, 'key' | 'label'> & Partial<Pick<Field, 'validation_type' | 'options'>>;

const opWords: Record<string, string> = { is: '是', is_not: '不是', set: '已填写', unset: '未填写' };

/** A condition in words, as "{category_id} is Long boards". */
export function conditionText(when: NonNullable<Step['when']>, names: Record<string, string> = {}): string {
  const op = opWords[when.op] ?? when.op;
  if (when.op === 'set' || when.op === 'unset') return `{${when.value}} ${op}`;
  const to = when.value === 'category_id' ? (names[when.to ?? ''] ?? when.to ?? '') : (when.to ?? '');
  return `{${when.value}} ${op}“${to}”`;
}

function questionInput(q: Question): ValueInput {
  switch (q.type) {
    case 'date':
      return { kind: 'date' };
    case 'yes_no':
      return { kind: 'choices', options: [{ value: 'yes', label: '是' }, { value: 'no', label: '否' }] };
    case 'choice':
      return { kind: 'choices', options: (q.options ?? []).filter((o) => o.value).map((o) => ({ value: o.value, label: o.label || o.value })) };
  }
  return { kind: 'text' };
}

function fieldInput(f: ValueField | undefined): ValueInput {
  if (f?.validation_type === 'date') return { kind: 'date' };
  if (f?.validation_type === 'select') return { kind: 'choices', options: (f.options?.choices ?? []).map((c) => ({ value: c.value, label: c.label || c.value })) };
  return { kind: 'text' };
}

/**
 * The values the step at i can name, in its templates and its Only when,
 * by the rules saving checks with (flows.Check): those every run has, the
 * category from the start when the flow has only one, and those the steps
 * before it set; not those it sets itself. A value set by a step shown only
 * when something holds is still offered, said to be empty when it is
 * skipped. internal/flows/testdata/values.json pins this to the server.
 */
export function valuesBefore(
  d: Pick<Definition, 'category_ids' | 'steps'>,
  i: number,
  fields: readonly ValueField[] = [],
  names: Record<string, string> = {},
): AvailableValue[] {
  const out = new Map<string, AvailableValue & { maybe: boolean }>();
  const put = (key: string, label: string, from: string, input: ValueInput, when?: Step['when']) => {
    const before = out.get(key);
    // Empty only if every step that sets it may be skipped.
    const maybe = !!when && (!before || before.maybe);
    const note = maybe ? `当${from}被跳过时为空：它的显示条件是 ${conditionText(when!, names)}。` : undefined;
    out.delete(key);
    out.set(key, { key, label, from, input, maybe, note });
  };
  const every = '每次运行';
  put('today', '今天的日期', every, { kind: 'date' });
  put('now', '当前的日期和时间', every, { kind: 'text' });
  put('user', '运行流程的人', every, { kind: 'text' });
  put('flow', '流程的名称', every, { kind: 'text' });
  if (d.category_ids.length === 1) {
    const from = '流程唯一的分类';
    put('category', '分类', from, { kind: 'category' });
    put('category_id', '分类（按 ID）', from, { kind: 'category' });
  }
  const byKey = new Map(fields.map((f) => [f.key, f]));
  const named = (s: Step) => `${kindLabels[s.kind]}${s.title ? `：${s.title}` : ''}`;
  for (const s of d.steps.slice(0, Math.max(0, i))) {
    const from = named(s);
    switch (s.kind) {
      case 'choose_category':
        put('category', '分类', from, { kind: 'category' }, s.when);
        put('category_id', '分类（按 ID）', from, { kind: 'category' }, s.when);
        break;
      case 'form':
        for (const q of s.questions ?? []) if (q.key) put(q.key, q.label || q.key, from, questionInput(q), s.when);
        break;
      case 'set_fields':
        for (const row of s.fields ?? []) if (row.field) put(row.field, byKey.get(row.field)?.label ?? row.field, from, fieldInput(byKey.get(row.field)), s.when);
        break;
      case 'find':
      case 'create':
        put('asset', '它的名称', from, { kind: 'text' }, s.when);
        put('asset_id', '它的 ID', from, { kind: 'text' }, s.when);
        put('code', '它的编号', from, { kind: 'text' }, s.when);
        // The asset found or filed brings its field values.
        for (const f of fields) put(f.key, f.label, from, fieldInput(f), s.when);
        break;
      case 'link':
        put('linked', '关联到的资产', from, { kind: 'text' }, s.when);
        break;
    }
  }
  return [...out.values()].map(({ maybe: _, ...v }) => v);
}

/**
 * Narrows values to those whose key has what was typed, those
 * whose key starts with it first.
 */
export function suggest(values: readonly AvailableValue[], typed: string, today: string = todayHere()): AvailableValue[] {
  const t = typed.toLowerCase();
  // A date counted from today is offered wherever today is, just after
  // it. It is no value of its own (valuesBefore, and saving, know only
  // today), so it is added here, where values are suggested.
  const all = values.flatMap((v) => (v.key === 'today' ? [v, countedFromToday(v, today)] : [v]));
  const has = all.filter((v) => v.key.includes(t));
  return [...has.filter((v) => v.key.startsWith(t)), ...has.filter((v) => !v.key.startsWith(t))];
}

/** The suggestion of a date counted from today, with what it comes to now. */
function countedFromToday(v: AvailableValue, today: string): AvailableValue {
  return {
    key: 'today+3m',
    label: '从今天起算的日期',
    from: v.from,
    input: { kind: 'date' },
    note: `从今天起三个月是 ${shift(today, '+3m')}。可更改数字和单位：d 表示天、w 表示周、m 表示月、y 表示年；- 表示往前算。`,
  };
}

/** The names a template has that none of these values is, in order, once each. */
export function unknownNames(template: string | undefined, values: readonly AvailableValue[]): string[] {
  const known = new Set(values.map((v) => v.key));
  return [...new Set(references(template).filter((r) => !known.has(r)))];
}

/**
 * What the editor knows of the flow's categories, for checking Set fields
 * as the server does: the fields any of them records, and, by category,
 * its name and the keys of the fields it requires.
 */
export interface FlowCatalog {
  fields: Field[];
  required: Record<string, string[]>;
  names: Record<string, string>;
}

/**
 * What stops a flow being saved that the editor can tell without the
 * server: the shape of its steps, that each has what it needs from those
 * before it, and, given its categories' fields, what Set fields sets.
 */
export function checkFlow(d: Definition, catalog?: FlowCatalog): FlowProblem[] {
  const out: FlowProblem[] = [];
  if (!d.category_ids.length) out.push({ message: '请至少选择一个用于存入或取出的分类。' });
  const searching = d.steps.length === 1 && d.steps[0]!.kind === 'search';
  if (!searching && (!d.steps.length || d.steps[d.steps.length - 1]!.kind !== 'done')) out.push({ message: '流程必须以“完成”步骤结束。' });
  if (d.public && !searching) out.push({ message: '只有仅用于搜索的流程才能向未登录访客开放。' });
  let category = d.category_ids.length === 1;
  let asset = false;
  let filing = d.category_ids;
  // What earlier steps set, for the values Set fields names; the photo
  // questions asked; and what Set fields gives the next Create.
  const set = new Set(['today', 'now', 'user', 'flow', ...(category ? ['category', 'category_id'] : [])]);
  let fieldsKnown = false;
  const photos = new Set<string>();
  let pending: { when: Step['when']; keys: string[] }[] = [];
  const byKey = new Map((catalog?.fields ?? []).map((f) => [f.key, f]));
  const label = (key: string) => byKey.get(key)?.label ?? key;
  const ids = new Set<string>();
  d.steps.forEach((s, i) => {
    const bad = (message: string) => out.push({ step: s.id, message });
    // The editor gives each step its ID (withStepIDs), so these are for a
    // flow made some other way.
    if (!stepID.test(s.id)) bad('此步骤没有可用的 ID：请移除后重新添加。');
    else if (ids.has(s.id)) bad('此步骤的 ID 与其他步骤相同：请移除后重新添加。');
    ids.add(s.id);
    switch (s.kind) {
      case 'choose_category':
        if (s.fixed && !d.category_ids.includes(s.fixed)) bad('它的固定分类不在流程使用的分类中。');
        filing = s.fixed ? [s.fixed] : s.categories?.length ? s.categories : d.category_ids;
        category = true;
        set.add('category').add('category_id');
        break;
      case 'form': {
        const seen = new Set<string>();
        for (const q of s.questions ?? []) {
          if (!questionKey.test(q.key)) bad(`问题的键只能包含小写字母、数字和下划线 _：“${q.key}”。`);
          else if (seen.has(q.key)) bad(`问题 ${q.key} 被询问了两次。`);
          seen.add(q.key);
          if (!q.label.trim()) bad(`问题 ${q.key} 需要一个标签。`);
          if (q.type === 'choice') {
            if (!q.options?.length) bad(`“${q.label || q.key}”需要提供选项。`);
            const values = new Set<string>();
            for (const o of q.options ?? []) {
              if (!o.value.trim()) bad(`“${q.label || q.key}”的每个选项都需要一个值。`);
              else if (values.has(o.value)) bad(`“${q.label || q.key}”重复提供了“${o.value}”。`);
              values.add(o.value);
            }
          }
          // A period that does not read is said once, below, and not again
          // as text that does not suit the question.
          if (!references(q.default).length && !periodProblems(q.default).length) {
            const p = answerProblem(q, q.default ?? '');
            if (p) bad(`“${q.label || q.key}”的默认值${p}。`);
          } else if (onlyPeriod(q.default)) {
            const p = answerProblem(q, periodSample);
            if (p) bad(`“${q.label || q.key}”的默认值是日期 ${q.default}，而该问题的答案${p}。`);
          }
          for (const p of periodProblems(q.default)) bad(`“${q.label || q.key}”的默认值：${p}。`);
        }
        for (const q of s.questions ?? []) {
          set.add(q.key);
          if (q.type === 'photo') photos.add(q.key);
        }
        break;
      }
      case 'set_fields': {
        const on = setsOn(d.steps, i);
        if (!on) bad('它没有把字段设置到任何资产：请放到“创建”之前，或“查找”或“创建”之后。');
        if (!s.fields?.length && !s.photo) bad('请至少添加一个要设置的字段。');
        const seen = new Set<string>();
        const keys: string[] = [];
        for (const row of s.fields ?? []) {
          if (!row.field) {
            bad('请选择每一行要设置的字段。');
            continue;
          }
          if (catalog && !byKey.has(row.field)) bad(`流程的分类所记录的字段中没有键为“${row.field}”的字段。`);
          if (seen.has(row.field)) bad(`它重复设置了 ${label(row.field)}。`);
          seen.add(row.field);
          keys.push(row.field);
          for (const ref of references(row.value)) {
            if (!set.has(ref) && !(fieldsKnown && byKey.has(ref))) bad(`${label(row.field)} 的值引用了 {${ref}}，而前面的步骤都没有设置它。`);
          }
          const f = byKey.get(row.field);
          if (f && !references(row.value).length && !periodProblems(row.value).length) {
            const p = fieldValueProblem(f, row.value);
            if (p) bad(`${f.label}：“${row.value}”${p}。`);
          } else if (f && onlyPeriod(row.value)) {
            const p = fieldValueProblem(f, periodSample);
            if (p) bad(`${f.label} 不能设为 ${row.value}（这是一个日期）：日期${p}。`);
          }
          for (const p of periodProblems(row.value)) bad(`${label(row.field)} 的值：${p}。`);
        }
        if (s.photo) {
          const m = /^\{([a-z][a-z0-9_]*)\}$/.exec(s.photo);
          if (!m || !photos.has(m[1]!)) bad('它的照片必须是此前某个照片问题的答案。');
        }
        for (const k of keys) set.add(k);
        if (on === 'new') pending.push({ when: s.when, keys });
        break;
      }
      case 'find':
        if (!s.find_by?.length) bad('请至少选择一种查找方式：扫描、搜索或列表。');
        asset = fieldsKnown = true;
        set.add('asset').add('asset_id').add('code');
        break;
      case 'create': {
        if (!category) bad('它需要一个分类：请在它之前添加“选择分类”，或让流程只使用一个分类。');
        if (!s.name?.trim()) bad('需要为新资产指定名称，例如 {name}。');
        if (s.location?.mode === 'fixed' && !s.location.asset_id) bad('请选择它存放的位置。');
        if (s.code) {
          const p = codeSeriesProblem(s.code);
          if (p) bad(`它的编号：${p}。`);
        }
        if (catalog) {
          // Every field a category it may file into requires is set before
          // it, by a step with no condition or one only for that category.
          const w = s.when;
          const into = w && w.value === 'category_id' && w.op === 'is' && w.to ? [w.to] : filing;
          for (const cat of into) {
            const filled = new Set(
              pending.filter((p) => !p.when || (p.when.value === 'category_id' && p.when.op === 'is' && p.when.to === cat)).flatMap((p) => p.keys),
            );
            const left = (catalog.required[cat] ?? []).filter((k) => !filled.has(k)).map(label);
            if (left.length) bad(`${catalog.names[cat] ?? cat} 需要 ${left.join('、')}，但之前的“设置字段”步骤没有设置。`);
          }
        }
        pending = [];
        asset = fieldsKnown = true;
        set.add('asset').add('asset_id').add('code');
        break;
      }
      case 'label':
        if (!asset) bad('它需要前面步骤中找到或创建的资产。');
        if (s.label?.mode === 'print' && !s.label.destination) bad('请选择打印所用的打印机或打印机池。');
        break;
      case 'change':
        if (!asset) bad('它需要前面步骤中找到或创建的资产。');
        if (!s.changes?.length) bad('请至少添加一项变更。');
        for (const c of s.changes ?? []) {
          if (c.kind === 'place' && !c.asset_id) bad('请选择它要移到的位置。');
          if (c.kind === 'category' && !c.category_id) bad('请选择它要移到的分类。');
          if (c.kind === 'hook' && !c.hook) bad('请选择要触发的钩子。');
        }
        break;
      case 'link':
        if (!asset) bad('它需要前面步骤中找到或创建的资产。');
        if (!s.relation_type) bad('请选择它如何关联。');
        if (s.find && s.assets?.length) bad('它只能关联查找到的资产或你指定的资产，不能两者同时指定。');
        if (!s.find && !s.assets?.length) bad('请选择关联对象：由运行者查找的资产，或你指定的资产。');
        if (s.find && !s.find.find_by.length) bad('请至少选择一种查找方式：扫描、搜索或列表。');
        for (const ref of references(s.find?.match?.value)) {
          if (!set.has(ref) && !(fieldsKnown && byKey.has(ref))) bad(`它的匹配引用了 {${ref}}，而前面的步骤都没有设置它。`);
        }
        if (s.allow_create && !s.create_category) bad('请选择新资产要归入的分类。');
        set.add('linked');
        break;
      case 'done':
        if (i !== d.steps.length - 1) bad('“完成”必须是最后一步。');
        break;
      case 'search': {
        if (d.steps.length !== 1) bad('搜索步骤必须是流程中唯一的步骤。');
        const wait = s.reset_after ?? 0;
        if (wait !== 0 && (wait < minResetAfter || wait > maxResetAfter)) bad(`闲置 ${minResetAfter} 到 ${maxResetAfter} 秒后会自动清除，也可设为从不（0）。`);
        break;
      }
    }
  });
  return out;
}

/** The least and most a Search step waits, unused, before it clears, as the server allows (flows.MinResetAfter). */
export const minResetAfter = 10;
export const maxResetAfter = 86400;

/** Whether a template, such as {owner}: {what}, names a value. */
function names(template: string | undefined, key: string): boolean {
  return (template ?? '').includes(`{${key}}`);
}

/**
 * Which of these steps name a value, by its key: in a template (a heading,
 * text, name, default, field's value, photo or match) or in the condition
 * they are shown on. Renaming a question's key leaves them naming what no
 * step sets.
 */
export function stepsUsing(steps: readonly Step[], key: string): Step[] {
  if (!key) return [];
  return steps.filter(
    (s) =>
      s.when?.value === key ||
      [s.title, s.text, s.name, s.photo, s.match?.value, s.find?.match?.value].some((t) => names(t, key)) ||
      (s.fields ?? []).some((f) => names(f.value, key)) ||
      (s.questions ?? []).some((q) => names(q.default, key)) ||
      (s.changes ?? []).some((c) => names(c.note, key)),
  );
}

/** The problems that belong to a step, or to the flow as a whole (no step). */
export function problemsOf(problems: readonly FlowProblem[], step?: string): string[] {
  return problems.filter((p) => (p.step ?? '') === (step ?? '')).map((p) => p.message);
}

/** An address made from a name: lowercase letters, digits and -. */
export function slugFrom(name: string): string {
  return name
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64);
}
