import { describe, expect, it } from 'vitest';
import type { DriverInfo, LabelStockSize } from './models';
import { describeChanges, describeStock, driverName, mediaFor, optionLabel, optionValueLabel, stockFor } from './stock';

const size = (name: string, width_mm: number, length_mm = 0, gap_mm = 0): LabelStockSize => ({ id: name, name, width_mm, length_mm, gap_mm });

describe('describeStock', () => {
  it('says the size, the gap, or that the roll is continuous', () => {
    expect(describeStock(size('Bins', 60, 40, 3))).toBe('60 × 40 mm，间距 3 mm');
    expect(describeStock(size('Tags', 25.4, 12.7))).toBe('25.4 × 12.7 mm');
    expect(describeStock(size('Tape', 50))).toBe('50 mm 连续');
  });
});

describe('stockFor', () => {
  const tspl: DriverInfo = {
    driver: 'tspl', models: ['Rollo X1038'], media: [],
    custom_stock: { max_width_mm: { 'Rollo X1038': 105.6 }, min_length_mm: 10, max_length_mm: 1000 },
  };
  const brother: DriverInfo = { driver: 'brother_ql', models: ['QL-810W'], media: [] };
  const stock = [size('Bins', 60, 40, 3), size('Wide', 150, 100)];

  it('offers what the model is wide enough for', () => {
    expect(stockFor(tspl, 'Rollo X1038', stock).map((s) => s.name)).toEqual(['Bins']);
  });

  it('offers nothing to drivers that take only their own rolls, or unknown models', () => {
    expect(stockFor(brother, 'QL-810W', stock)).toEqual([]);
    expect(stockFor(tspl, 'Rollo X9999', stock)).toEqual([]);
    expect(stockFor(undefined, 'Rollo X1038', stock)).toEqual([]);
  });
});

describe('mediaFor', () => {
  const brother: DriverInfo = {
    driver: 'brother_ql', models: ['QL-810W', 'QL-1100'],
    media: [
      { id: 'dk-22205', name: 'DK-22205 62 mm continuous', width_mm: 62, die_cut: false },
      { id: 'dk-11241', name: 'DK-11241 102 × 152 mm die-cut', width_mm: 102, length_mm: 152, die_cut: true, models: ['QL-1100'] },
    ],
  };

  it('offers the rolls that name the model, or name none', () => {
    expect(mediaFor(brother, 'QL-1100').map((m) => m.id)).toEqual(['dk-22205', 'dk-11241']);
    expect(mediaFor(brother, 'QL-810W').map((m) => m.id)).toEqual(['dk-22205']);
    expect(mediaFor(undefined, 'QL-810W')).toEqual([]);
  });
});

describe('describeChanges', () => {
  it('says what a change would affect, or nothing', () => {
    expect(describeChanges({ stranded: [], categories: [], pools: [] })).toEqual([]);
    expect(
      describeChanges({
        stranded: [
          { template_id: 't', template_name: 'Bin tag', destination: 'printer:a', target: 'Front desk', labels: 2 },
          { template_id: 't', template_name: 'Bin tag', destination: 'pool:b', target: 'Bench', labels: 1 },
          { template_id: 't', template_name: 'Bin tag', destination: 'printer:a', target: 'Front desk', labels: 4, move_to: 'w', move_to_name: 'Wide tag' },
        ],
        categories: [{ id: 'c1', name: 'Tools' }, { id: 'c2', name: 'Bins' }],
        pools: [{ id: 'b', name: 'Bench' }],
      }),
    ).toEqual([
      '2 张使用 Bin tag、等待发往 Front desk 的标签将不再适用。',
      '1 张使用 Bin tag、等待发往 Bench 的标签将不再适用。',
      '4 张使用 Bin tag、等待发往 Front desk 的标签将移至 Wide tag，即其分类中下一个合适的模板。',
      '没有打印机可适配这些分类 Tools, Bins 的标签模板。',
      'Bench 中的打印机将不再装载相同的标签纸。',
    ]);
  });
});

describe('printer words', () => {
  it('names drivers and their options as people know them', () => {
    expect(driverName('brother_ql')).toBe('Brother QL');
    expect(driverName('brother_td')).toBe('Brother TD');
    expect(driverName('tspl')).toBe('TSPL');
    expect(driverName('someday_driver')).toBe('someday_driver');
    expect(optionLabel('cut')).toBe('每张标签后裁切');
    expect(optionLabel('density')).toBe('浓度');
    expect(optionLabel('print_speed')).toBe('打印速度');
    expect(driverName('zpl')).toBe('Zebra ZPL');
    expect(optionValueLabel('tear_off')).toBe('撕下');
    expect(driverName('brother_ptouch')).toBe('Brother P-touch');
    expect(optionLabel('cut_after')).toBe('切断标签带');
    expect(optionValueLabel('last_label')).toBe('最后一张标签后');
    expect(optionValueLabel('right_side')).toBe('right side');
    expect(driverName('epson_labelworks')).toBe('Epson LabelWorks');
    expect(driverName('brady')).toBe('Brady');
    expect(optionLabel('part')).toBe('标签盒部件编号');
    expect(optionValueLabel('printer')).toBe('按打印机菜单中的设置');
    expect(optionValueLabel('never')).toBe('从不');
    expect(driverName('xtool')).toBe('xTool');
    expect(driverName('dymo_labelmanager')).toBe('DYMO LabelManager');
    expect(optionLabel('tape_type')).toBe('标签带颜色');
    expect(optionValueLabel('black_on_white')).toBe('白底黑字');
    expect(optionLabel('allow_unknown_firmware')).toContain('固件');
    expect(driverName('grbl')).toBe('GRBL 激光');
    expect(driverName('ruida')).toBe('Ruida 激光控制器');
    expect(optionLabel('work_width_mm')).toBe('工作区左右尺寸（mm）');
    expect(optionValueLabel('bottom_left')).toBe('左前');
    expect(driverName('escpos')).toBe('ESC/POS');
    expect(driverName('phomemo')).toBe('Phomemo');
    expect(optionLabel('head_dots')).toBe('打印头宽度（点）');
    expect(optionValueLabel('partial')).toBe('部分裁切，留一小段连接');
    expect(driverName('niimbot')).toBe('Niimbot');
    expect(optionLabel('print_task')).toBe('打印任务（取决于固件）');
    expect(optionValueLabel('b21_v1')).toBe('B21（第一版固件）');
    expect(driverName('dpl')).toBe('Datamax and Honeywell DPL');
    expect(driverName('sbpl')).toBe('SATO SBPL');
    expect(driverName('ezpl')).toBe('Godex EZPL');
    expect(optionLabel('media_sensor')).toBe('标签传感器');
    expect(optionLabel('heat')).toBe('热度（浓度）');
    expect(optionValueLabel('mark')).toBe('按黑色标记');
    expect(optionLabel('darkness')).toBe('浓度');
    expect(optionLabel('format')).toBe('图像格式');
    expect(optionLabel('rfid')).toBe('写入 RFID 标签');
    expect(optionLabel('rfid_tries')).toBe('RFID 标签尝试次数');
    expect(optionLabel('rfid_on_failure')).toBe('RFID 失败时的操作');
    expect(optionLabel('some_future_option')).toBe('Some future option');
    expect(optionValueLabel('auto')).toBe('自动');
    expect(optionValueLabel('left')).toBe('左侧');
    expect(optionValueLabel('right')).toBe('右侧');
    expect(optionValueLabel('light')).toBe('浅');
    expect(optionValueLabel('medium')).toBe('中等');
    expect(optionValueLabel('normal')).toBe('正常');
    expect(optionValueLabel('dark')).toBe('深');
    expect(optionValueLabel('skip')).toBe('跳过');
    expect(optionValueLabel('pause')).toBe('暂停');
    expect(optionValueLabel('error')).toBe('报错');
    expect(optionValueLabel('jpeg')).toBe('JPEG');
    expect(optionValueLabel('openpaper')).toBe('OpenPaper');
    expect(optionValueLabel('black_on_fluorescent_red')).toBe('荧光红底黑字');
    expect(optionValueLabel('white_on_clear')).toBe('透明底白字');
    expect(optionValueLabel('blue_on_white')).toBe('白底蓝字');
    expect(optionValueLabel('red_on_white')).toBe('白底红字');
    expect(driverName('display')).toBe('电子纸显示屏');
    expect(driverName('solum')).toBe('SoluM 货架标签');
    expect(driverName('test-laser')).toBe('测试激光（模拟）');
  });
});
