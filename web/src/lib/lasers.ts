// Lasers (docs/printing.md#lasers): one-shot printers, which engrave a label
// onto a workpiece. What the Lasers page works out from what the API gives.

import type { DriverInfo, LaserCalibration, LaserJobState, LaserPlacement, MarkLayout, Material, OneShotModel, Printer, RectMM, TemplateSummary } from './models';
import type { Corner } from './template';

/** The printers that are lasers, each with its model as its driver describes it. */
export function lasersOf(printers: Printer[], drivers: DriverInfo[]): { printer: Printer; model: OneShotModel }[] {
  const out: { printer: Printer; model: OneShotModel }[] = [];
  for (const p of printers) {
    const model = drivers.find((d) => d.driver === p.driver)?.one_shot?.find((m) => m.id === p.model);
    if (model) out.push({ printer: p, model: { ...model, ...workArea(model, p.options) } });
  }
  return out;
}

/** A laser's work area: its model's, or the one its options set, for a driver whose machines come in many sizes. */
export function workArea(model: OneShotModel, options: Record<string, unknown> | null | undefined): { work_width_mm: number; work_height_mm: number } {
  const side = (v: unknown, fallback: number) => (typeof v === 'number' && v > 0 ? v : fallback);
  return { work_width_mm: side(options?.work_width_mm, model.work_width_mm), work_height_mm: side(options?.work_height_mm, model.work_height_mm) };
}

/** A template's size in millimeters. */
export function templateMM(t: Pick<TemplateSummary, 'units' | 'width' | 'height'>): { width: number; height: number } {
  const k = t.units === 'in' ? 25.4 : 1;
  return { width: round2(t.width * k), height: round2(t.height * k) };
}

function round2(v: number): number {
  return Math.round(v * 100) / 100;
}

/** A job's state as people say it. */
export function jobStateText(state: LaserJobState | string): string {
  switch (state) {
    case 'prepared':
      return '已准备，尚未启动';
    case 'ready':
      return '已发送就绪：请按机器上的按钮开始';
    case 'running':
      return '运行中';
    case 'paused':
      return '已暂停';
    case 'done':
      return '已完成';
    case 'cancelled':
      return '已取消';
    case 'failed':
      return '失败';
    case 'discarded':
      return '已丢弃：被另一项任务取代';
  }
  return state;
}

/** Whether a job is under way on its machine. */
export function underWay(state: LaserJobState | string | undefined): boolean {
  return state === 'ready' || state === 'running' || state === 'paused';
}

/** An interlock as people say it. */
export function interlockName(name: string): string {
  switch (name) {
    case 'lid':
      return '机盖';
    case 'safety_key':
      return '安全钥匙';
    case 'flame':
      return '火焰检测';
    case 'exhaust':
      return '排风';
    case 'drawer':
      return '抽屉';
    case 'machine':
      return '机器';
    case 'firmware':
      return '固件';
  }
  return name;
}

/** A material's settings in a line, such as "雕刻：功率 30%、速度 150 mm/s、1 遍、每英寸 254 线；切割：…". */
export function describeMaterial(m: Material): string {
  const passes = (n: number) => `${n} 遍`;
  let s = `雕刻：功率 ${m.engrave.power}%、速度 ${m.engrave.speed} mm/s、${passes(m.engrave.passes)}、每英寸 ${m.engrave.lpi} 线`;
  s += m.cut ? `；切割：功率 ${m.cut.power}%、速度 ${m.cut.speed} mm/s、${passes(m.cut.passes)}` : '；不切割';
  if (m.from_back) s += '；从背面雕刻，镜像';
  return s;
}

/** An ID for a material of a laser's own, from its name: "Oak, 6 mm" is oak-6-mm. */
export function materialID(name: string): string {
  return (
    name
      .toLowerCase()
      .normalize('NFKD')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 64)
      .replace(/-+$/, '') || 'material'
  );
}

/** Where the label went on its workpiece, turned with it; jobs recorded before pieces turned give only label. */
export function placedOf(p: LaserPlacement): RectMM {
  return p.placed && p.placed.width > 0 ? p.placed : p.label;
}

/** The SVG transform turning a workpiece, and what is on it, as it lies on the bed: clockwise about its center. */
export function turnOf(p: LaserPlacement): string {
  const a = p.angle_deg ?? 0;
  if (!a) return '';
  const w = p.workpiece;
  return `rotate(${a} ${w.x + w.width / 2} ${w.y + w.height / 2})`;
}

/** A corner of the workpiece as people say it. */
export function cornerName(c: Corner | '' | undefined): string {
  switch (c) {
    case 'top_left':
      return '左上角';
    case 'top_right':
      return '右上角';
    case 'bottom_left':
      return '左下角';
    case 'bottom_right':
      return '右下角';
  }
  return '居中';
}

/** Where the calibration marks' scrap goes, in a sentence. */
export function scrapText(l: MarkLayout): string {
  const [x, y, w, h] = l.scrap.map(round1);
  return `请铺设至少 ${w} × ${h} mm 的浅色废料，使其左上角距工作区域左侧 ${x} mm、距上侧 ${y} mm`;
}

/** A calibration in a sentence: its height, how many marks fitted, and how closely. */
export function calibrationText(c: LaserCalibration | null): string {
  if (!c) return '尚未校准：请先雕刻标记，然后查找它们。';
  const when = new Date(c.created_at).toLocaleString();
  return `已于 ${when} 完成校准，适用于高出加工床 ${c.z_mm} mm 的表面；使用了 ${c.marks} 个标记，拟合误差在 ${c.rms_mm} mm 以内（最差 ${c.max_mm} mm）。`;
}

/** Whether a height is near enough a calibration's to place by its camera. */
export function heightFits(c: LaserCalibration | null, z: number, tolerance: number): boolean {
  return !!c && Math.abs(z - c.z_mm) <= tolerance + 1e-9;
}

function round1(v: number): number {
  return Math.round(v * 10) / 10;
}
