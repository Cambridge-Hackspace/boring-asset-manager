// Custom label stock (docs/printing.md): rolls known by their size alone, which
// printers whose drivers take any size may have loaded.

import type { DriverInfo, DriverMedia, LabelStockSize, PrinterChanges } from './models';

/** A stock's size in words: "60 × 40 mm, 3 mm gap" or "50 mm continuous". */
export function describeStock(s: LabelStockSize): string {
  const mm = (n: number) => `${Number(n.toFixed(2))}`;
  if (!s.length_mm) return `${mm(s.width_mm)} mm 连续`;
  return `${mm(s.width_mm)} × ${mm(s.length_mm)} mm${s.gap_mm ? `，间距 ${mm(s.gap_mm)} mm` : ''}`;
}

/**
 * The custom stock a model of a driver can take: none when the driver takes
 * only its own rolls, else what is no wider than the model takes.
 */
export function stockFor<T extends LabelStockSize>(driver: DriverInfo | undefined, model: string, stock: T[]): T[] {
  const widest = driver?.custom_stock?.max_width_mm[model];
  if (widest === undefined) return [];
  return stock.filter((s) => s.width_mm <= widest);
}

/** The built-in rolls a model of a driver takes: those that name it, or name no models. */
export function mediaFor(driver: DriverInfo | undefined, model: string): DriverMedia[] {
  return (driver?.media ?? []).filter((m) => !m.models || m.models.includes(model));
}

/** What changing a printer would affect, a sentence each; none when nothing. */
export function describeChanges(c: PrinterChanges): string[] {
  const out = c.stranded.map((s) => {
    const labels = `${s.labels} 张使用 ${s.template_name}、等待发往 ${s.target} 的标签`;
    return s.move_to_name ? `${labels}将移至 ${s.move_to_name}，即其分类中下一个合适的模板。` : `${labels}将不再适用。`;
  });
  if (c.categories.length) {
    const names = c.categories.map((x) => x.name).join(', ');
    out.push(`没有打印机可适配${c.categories.length === 1 ? '该分类' : '这些分类'} ${names} 的标签模板。`);
  }
  for (const p of c.pools) out.push(`${p.name} 中的打印机将不再装载相同的标签纸。`);
  return out;
}

const driverNames: Record<string, string> = {
  brother_ql: 'Brother QL',
  brother_ptouch: 'Brother P-touch',
  brother_td: 'Brother TD',
  brady: 'Brady',
  dymo_labelmanager: 'DYMO LabelManager',
  dymo_labelwriter: 'DYMO LabelWriter',
  epson_labelworks: 'Epson LabelWorks',
  niimbot: 'Niimbot',
  tspl: 'TSPL',
  zpl: 'Zebra ZPL',
  epl2: 'Zebra EPL2',
  escpos: 'ESC/POS',
  phomemo: 'Phomemo',
  dpl: 'Datamax and Honeywell DPL',
  sbpl: 'SATO SBPL',
  ezpl: 'Godex EZPL',
  display: '电子纸显示屏',
  openepaperlink: 'OpenEPaperLink 标签',
  trmnl: 'TRMNL',
  paperlesspaper: 'paperlesspaper OpenPaper',
  solum: 'SoluM 货架标签',
  'test-laser': '测试激光（模拟）',
  xtool: 'xTool',
  grbl: 'GRBL 激光',
  ruida: 'Ruida 激光控制器',
};

/** A printer driver as people know it: "Brother QL" rather than brother_ql. */
export function driverName(driver: string): string {
  return driverNames[driver] ?? driver;
}

const optionLabels: Record<string, string> = {
  allow_unknown_firmware: '允许此型号使用 BAM! 未知的固件',
  baud: '串口速度（波特率）',
  calibrate: '每次打印任务前校准',
  chain: '连续打印标签，节省任务之间的标签带',
  compress: '压缩标签',
  cut: '每张标签后裁切',
  cut_after: '切断标签带',
  density: '浓度',
  darkness: '浓度',
  format: '图像格式',
  flame_hold_minutes: '检测到火焰后禁止启动的时长（分钟）',
  feed_mm: '每张标签后的走纸量（mm）',
  fill_light: '拍照补光强度（%）',
  camera_port: '摄像头端口（V1 固件）',
  file_name: '控制器上的名称',
  frame_power: '走边框时的功率（%）',
  frame_speed: '走边框速度（mm/s）',
  half_cut: '标签之间半切',
  head_dots: '打印头宽度（点）',
  heat: '热度（浓度）',
  image_module: '用于标签图像的内存模块',
  magic: 'Swizzle 密钥',
  margin_mm: '每张标签前后的边距（mm）',
  max_power_s: '满功率时的 S 值',
  media_sensor: '标签传感器',
  media_type: '介质类型',
  mirror: '镜像打印标签，适用于透明标签带',
  origin: '原点',
  part: '标签盒部件编号',
  print_mode: '每张标签打印后的操作',
  print_speed: '打印速度',
  print_task: '打印任务（取决于固件）',
  refresh_seconds: '重新查询间隔（秒）',
  reply_port: '接收回复的端口',
  rfid: '写入 RFID 标签',
  rfid_tries: 'RFID 标签尝试次数',
  rfid_on_failure: 'RFID 失败时的操作',
  roll: '纸卷（双卷型号）',
  rotate_180: '将标签旋转 180 度',
  rx_buffer: '接收缓冲区（字节）',
  speed: '速度（英寸/秒）',
  stx_etx: '用 STX 和 ETX 包裹任务',
  tape_type: '标签带颜色',
  work_height_mm: '工作区前后尺寸（mm）',
  work_width_mm: '工作区左右尺寸（mm）',
};

const optionValueLabels: Record<string, string> = {
  b1: 'B1',
  b21_v1: 'B21（第一版固件）',
  cutter: '裁切',
  d110: 'D110',
  direct: '热敏',
  each_label: '每张标签后',
  full: '完全',
  gap: '按标签间隙',
  mark: '按黑色标记',
  last_label: '最后一张标签后',
  never: '从不',
  none: '无',
  partial: '部分裁切，留一小段连接',
  peel_off: '剥离',
  printer: '按打印机菜单中的设置',
  png: 'PNG',
  bmp: 'BMP',
  jpeg: 'JPEG',
  openpaper: 'OpenPaper',
  bottom_left: '左前',
  bottom_right: '右前',
  tear_off: '撕下',
  top_left: '左后',
  top_right: '右后',
  transfer: '热转印（使用碳带）',
  light: '浅',
  medium: '中等',
  normal: '正常',
  dark: '深',
  auto: '自动',
  left: '左侧',
  right: '右侧',
  skip: '跳过',
  pause: '暂停',
  error: '报错',
  black_on_white: '白底黑字',
  black_on_blue: '蓝底黑字',
  black_on_red: '红底黑字',
  black_on_silver: '银底黑字',
  black_on_yellow: '黄底黑字',
  black_on_gold: '金底黑字',
  black_on_green: '绿底黑字',
  black_on_fluorescent_green: '荧光绿底黑字',
  black_on_fluorescent_red: '荧光红底黑字',
  white_on_clear: '透明底白字',
  white_on_black: '黑底白字',
  blue_on_white: '白底蓝字',
  red_on_white: '白底红字',
};

/** A driver option's value as a form shows it: "Tear it off" rather than tear_off. */
export function optionValueLabel(value: string): string {
  return optionValueLabels[value] ?? value.replace(/_/g, ' ');
}

/** A driver option as a form labels it: "Cut after each label" rather than cut. */
export function optionLabel(name: string): string {
  if (optionLabels[name]) return optionLabels[name];
  const words = name.replace(/_/g, ' ');
  return words.charAt(0).toUpperCase() + words.slice(1);
}
