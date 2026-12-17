// The asset search language (docs/data-model.md#queries), as the query
// builder writes it: keys, the comparisons each takes, and quoting.

import type { Category, Field } from './models';

export type KeyKind = 'text' | 'number' | 'date' | 'choice' | 'person' | 'bool';

/** Something a query can search by. */
export interface QueryKey {
  key: string;
  label: string;
  kind: KeyKind;
  /** For choices: what the key may be, as [value written, label shown]. */
  choices?: [string, string][];
  /** Whether IS EMPTY means anything for it. */
  emptiable: boolean;
}

/** A comparison the builder offers: what it writes, and how it reads. */
export interface QueryOp {
  op: string;
  label: string;
  /** IS EMPTY and IS NOT EMPTY take no value. */
  noValue?: boolean;
}

const textOps: QueryOp[] = [
  { op: '~', label: '包含' },
  { op: '=', label: '是' },
  { op: '!=', label: '不是' },
  { op: '!~', label: '不包含' },
];
// Text also matches through related terms and despite typing mistakes (docs/data-model.md#related-terms).
const wordOps: QueryOp[] = [...textOps, { op: '~~', label: '包含或相关词' }];
const numberOps: QueryOp[] = [
  { op: '=', label: '=' },
  { op: '!=', label: '≠' },
  { op: '<', label: '<' },
  { op: '<=', label: '≤' },
  { op: '>', label: '>' },
  { op: '>=', label: '≥' },
];
const dateOps: QueryOp[] = [
  { op: '=', label: '当天' },
  { op: '<', label: '之前' },
  { op: '>', label: '之后' },
  { op: '<=', label: '当天或之前' },
  { op: '>=', label: '当天或之后' },
];
const choiceOps: QueryOp[] = [
  { op: '=', label: '是' },
  { op: '!=', label: '不是' },
];
const boolOps: QueryOp[] = [{ op: '=', label: '是' }];
const emptyOps: QueryOp[] = [
  { op: 'IS EMPTY', label: '为空', noValue: true },
  { op: 'IS NOT EMPTY', label: '不为空', noValue: true },
];

/** The comparisons a key takes. */
export function opsFor(k: QueryKey): QueryOp[] {
  const base = { text: wordOps, person: textOps, number: numberOps, date: dateOps, choice: choiceOps, bool: boolOps }[k.kind];
  return k.emptiable ? [...base, ...emptyOps] : base;
}

/**
 * The categories as choices, each once: by name, or by its path (as
 * "Shop > Saws", which the server also matches) where categories share a
 * name, so that each choice says which category it means.
 */
export function categoryChoices(categories: Category[]): [string, string][] {
  const byId = new Map(categories.map((c) => [c.id, c]));
  const path = (c: Category): string => {
    const parts = [c.name];
    for (let p = c.parent_id ? byId.get(c.parent_id) : undefined, d = 0; p && d < 100; p = p.parent_id ? byId.get(p.parent_id) : undefined, d++) {
      parts.unshift(p.name);
    }
    return parts.join(' > ');
  };
  const named = new Map<string, number>();
  for (const c of categories) named.set(c.name, (named.get(c.name) ?? 0) + 1);
  const seen = new Set<string>();
  const out: [string, string][] = [];
  for (const c of categories) {
    const value = named.get(c.name)! > 1 ? path(c) : c.name;
    if (seen.has(value)) continue;
    seen.add(value);
    out.push([value, value]);
  }
  return out;
}

/**
 * What a query can search by: the keys every asset has, then each field,
 * by its key. Categories are offered as categoryChoices; signedIn adds
 * favorites.
 */
export function queryKeys(fields: Field[], categories: Category[], signedIn: boolean): QueryKey[] {
  const keys: QueryKey[] = [
    { key: 'name', label: '名称', kind: 'text', emptiable: false },
    { key: 'code', label: '编号', kind: 'text', emptiable: true },
    { key: 'category', label: '分类', kind: 'choice', emptiable: false, choices: categoryChoices(categories) },
    { key: 'in', label: '存放位置', kind: 'text', emptiable: true },
    {
      key: 'condition',
      label: '状态',
      kind: 'choice',
      emptiable: false,
      choices: [
        ['ok', '正常'],
        ['problem', '需要关注'],
        ['needs_maintenance', '需要维护'],
        ['out_of_service', '停用'],
      ],
    },
    {
      key: 'loan',
      label: '借出',
      kind: 'choice',
      emptiable: true,
      choices: [
        ['open', '借出中'],
        ['overdue', '已逾期'],
      ],
    },
    { key: 'assigned', label: '分配给', kind: 'person', emptiable: true },
    { key: 'created', label: '添加时间', kind: 'date', emptiable: false },
    { key: 'updated', label: '修改时间', kind: 'date', emptiable: false },
    { key: 'quantity', label: '数量', kind: 'number', emptiable: true },
  ];
  if (signedIn) keys.push({ key: 'favorite', label: '已收藏', kind: 'bool', emptiable: false, choices: [['true', '是'], ['false', '否']] });
  for (const f of [...fields].sort((a, b) => a.label.localeCompare(b.label))) {
    const k: QueryKey = { key: `field.${f.key}`, label: f.label, kind: 'text', emptiable: true };
    switch (f.validation_type) {
      case 'number':
        k.kind = 'number';
        break;
      case 'date':
        k.kind = 'date';
        break;
      case 'select':
        k.kind = 'choice';
        k.choices = (f.options?.choices ?? []).map((c) => [c.value, c.label]);
        break;
      case 'person':
        k.kind = 'person';
        break;
    }
    keys.push(k);
  }
  return keys;
}

// Words the language keeps for itself, which must be quoted as values.
const reserved = new Set(['and', 'or', 'not', 'in', 'is', 'empty', 'order', 'by', 'asc', 'desc']);

/**
 * A value as a query writes it: bare where it can be, in double quotes
 * where it has spaces, quotes or characters the language uses.
 */
export function quote(value: string): string {
  if (/^[^\s()=!~<>,"']+$/.test(value) && !reserved.has(value.toLowerCase())) return value;
  return '"' + value.replace(/\\/g, '\\\\').replace(/"/g, '\\"') + '"';
}

/** One condition in the builder. */
export interface Condition {
  key: string;
  op: string;
  value: string;
}

/** One condition as a query writes it; '' when it isn't finished. */
export function writeCondition(c: Condition): string {
  if (!c.key || !c.op) return '';
  if (c.op === 'IS EMPTY' || c.op === 'IS NOT EMPTY') return `${c.key} ${c.op}`;
  const v = c.value.trim();
  if (!v) return '';
  // me, unquoted, is whoever searches.
  return `${c.key} ${c.op} ${v.toLowerCase() === 'me' ? 'me' : quote(v)}`;
}

/**
 * The query the builder's conditions make: joined by AND for all of them,
 * OR for any, then sorted by sort if given. A query with OR and an order
 * keeps its order outside the conditions, which need no parentheses.
 */
export function buildQuery(conditions: Condition[], all: boolean, sort = '', descending = false): string {
  const parts = conditions.map(writeCondition).filter(Boolean);
  let q = parts.join(all ? ' AND ' : ' OR ');
  if (sort) q += `${q ? ' ' : ''}ORDER BY ${sort}${descending ? ' DESC' : ''}`;
  return q;
}

/** Where a query's mistake is, as the API reports it. */
export interface QueryProblem {
  message: string;
  start: number;
  end: number;
}

/** The query problem in an API error's body, if it holds one. */
export function queryProblemOf(body: unknown): QueryProblem | null {
  const qe = (body as { query_error?: QueryProblem } | null | undefined)?.query_error;
  return qe && typeof qe.start === 'number' && typeof qe.end === 'number' ? qe : null;
}
