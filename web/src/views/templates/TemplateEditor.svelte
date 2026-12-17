<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte';
  import { ApiError, request, requestBlob, type ProblemDetail } from '../../lib/api';
  import { messageOf } from '../../lib/errors';
  import { iconset } from '../../lib/iconset.svelte';
  import { startLiveRenderer, type Frame, type LiveRenderer, type LiveState, type PreviewData } from '../../lib/live/client';
  import type { Field, GeneratorInfo } from '../../lib/models';
  import { navigate } from '../../lib/router.svelte';
  import { PANELS_DEFAULT, PANELS_MAX, PANELS_MIN, clampPanels, storePanels, storedPanels } from '../../lib/panels';
  import { screenKey } from '../../lib/screen';
  import {
    elementIndex,
    gridStep,
    snap,
    inListOrder,
    moveElements,
    newElement,
    newNFCMark,
    newShape,
    placeholders,
    turnTemplate,
    type Alignment,
    type CodeLayout,
    type PrintArea,
    type TemplateDoc,
    type TemplateElement,
  } from '../../lib/template';
  import ArrangePanel from './editor/ArrangePanel.svelte';
  import Canvas from './editor/Canvas.svelte';
  import CommandSearch from './editor/CommandSearch.svelte';
  import ContextMenu, { type MenuItem } from './editor/ContextMenu.svelte';
  import type { Command } from './editor/commands';
  import Dock from './editor/Dock.svelte';
  import { panelSummaries } from './editor/summaries';
  import { Editor, provideEditor, toolNames, type Tool } from './editor/editor.svelte';
  import Icon from './editor/Icon.svelte';
  import LabelPanel from './editor/LabelPanel.svelte';
  import GridPanel from './editor/GridPanel.svelte';
  import HistoryPanel from './editor/HistoryPanel.svelte';
  import LayersPanel from './editor/LayersPanel.svelte';
  import OptionsBar from './editor/OptionsBar.svelte';
  import OverviewPanel from './editor/OverviewPanel.svelte';
  import PreviewPanel from './editor/PreviewPanel.svelte';
  import PrinterPanel from './editor/PrinterPanel.svelte';
  import PropertiesPanel from './editor/PropertiesPanel.svelte';
  import StatusBar from './editor/StatusBar.svelte';
  import Toolbox from './editor/Toolbox.svelte';

  // The template editor (docs/labels.md), laid out as Krita is: the toolbox on
  // the left, the tool's options across the top, the label in the middle,
  // panels down the right, and the status bar along the bottom. Tab hides
  // everything but the label.
  // /templates/new and /templates/:id/edit
  let { params }: { params: Record<string, string> } = $props();
  const routeId = untrack(() => params.id ?? '');
  const isNew = !routeId;
  const draftKey = `bam.template-draft.${routeId || 'new'}`;

  const editor = provideEditor(new Editor());
  const doc = $derived(editor.doc);

  let saved = $state(''); // the last saved document, as JSON
  let codeTypes = $state<GeneratorInfo[]>([]);
  // The codes a label can print, of all an asset can have.
  const generators = $derived(codeTypes.filter((g) => g.printable));
  let fields = $state<Field[]>([]);
  let loading = $state(true);
  let error = $state('');
  let status = $state('');
  let problems = $state<ProblemDetail[]>([]);
  let saving = $state(false);
  let draft = $state<{ doc: TemplateDoc; at: string } | null>(null);
  let notice = $state('');

  // The server's preview, while the live renderer cannot draw.
  let previewURL = $state('');
  let previewStale = $state(false);
  let previewProblems = $state<ProblemDetail[]>([]);
  // How each code was laid out, by element index, for its margins.
  let codeLayouts = $state<Record<number, CodeLayout>>({});
  let previewAsset = $state<{ id: string; name: string } | null>(null);
  // Where the printer chosen prints.
  let printArea = $state<PrintArea | null>(null);

  const dirty = $derived(JSON.stringify(doc) !== saved);
  const placeholderList = $derived(placeholders(fields.map((f) => f.key), codeTypes.map((g) => g.type)));
  const allProblems = $derived([...problems, ...previewProblems]);
  const problemElements = $derived(new Set(allProblems.map((p) => elementIndex(p.path)).filter((i): i is number => i !== null)));
  const labelProblems = $derived(Object.fromEntries(allProblems.filter((p) => elementIndex(p.path) === null && p.path).map((p) => [p.path, p.message])));
  const generalProblems = $derived(allProblems.filter((p) => !p.path));
  const problemsFor = (i: number) => allProblems.filter((p) => elementIndex(p.path) === i).map((p) => p.message);

  onMount(async () => {
    try {
      [codeTypes, fields] = await Promise.all([
        request<{ generators: GeneratorInfo[] }>('GET', '/generators').then((r) => r.generators ?? []),
        request<{ fields: Field[] }>('GET', '/fields').then((r) => r.fields ?? []),
      ]);
      if (generators.length && !generators.some((g) => g.type === editor.codeType)) editor.codeType = generators[0]!.type;
      if (!isNew) {
        const t = (await request<{ template: TemplateDoc }>('GET', `/templates/${encodeURIComponent(routeId)}`)).template;
        editor.load(
          inListOrder({
            id: t.id, name: t.name, units: t.units, width: t.width, height: t.height, dpi: t.dpi,
            ...(t.sizing === 'adaptive' ? { sizing: t.sizing, adapt: t.adapt } : {}),
            ...(t.layering ? { layering: t.layering } : {}),
            ...(t.feed ? { feed: t.feed } : {}),
            ...(t.guides ? { guides: t.guides } : {}),
            ...(t.turnable ? { turnable: true } : {}),
            elements: t.elements ?? [],
          }),
        );
      }
      saved = JSON.stringify(editor.doc);
      draft = readDraft();
    } catch (err) {
      error = messageOf(err);
    } finally {
      loading = false;
    }
    window.addEventListener('beforeunload', warnUnsaved);
  });

  onDestroy(() => {
    window.removeEventListener('beforeunload', warnUnsaved);
    if (previewURL) URL.revokeObjectURL(previewURL);
  });

  function warnUnsaved(event: BeforeUnloadEvent) {
    if (dirty) event.preventDefault();
  }

  // Unsaved work is kept in this browser, in case the tab closes.
  function readDraft(): { doc: TemplateDoc; at: string } | null {
    try {
      const raw = localStorage.getItem(draftKey);
      if (!raw) return null;
      const d = JSON.parse(raw) as { doc: TemplateDoc; at: string };
      return JSON.stringify(d.doc) === saved ? null : d;
    } catch {
      return null;
    }
  }
  $effect(() => {
    const json = JSON.stringify(doc);
    if (loading || draft) return;
    try {
      if (json === saved) localStorage.removeItem(draftKey);
      else localStorage.setItem(draftKey, JSON.stringify({ doc: JSON.parse(json), at: new Date().toISOString() }));
    } catch {
      // Storage unavailable: nothing to keep.
    }
  });

  function restoreDraft() {
    if (!draft) return;
    // Kept before layering, it is listed as it was drawn.
    editor.apply(inListOrder(draft.doc));
    draft = null;
  }

  function discardDraft() {
    draft = null;
    try {
      localStorage.removeItem(draftKey);
    } catch {
      // ignore
    }
  }

  // The live renderer draws the label in the browser, exactly as it will
  // print, at every change (docs/labels.md). Until it has loaded, or where it
  // cannot, the server renders the preview instead.
  let live: LiveRenderer | null = null;
  let liveState = $state<LiveState>('loading');
  let liveData = $state<PreviewData | null>(null);
  let frame = $state<Frame | null>(null);
  onMount(() => {
    live = startLiveRenderer(async (id) => (await requestBlob('GET', `/images/${encodeURIComponent(id)}/content`)).arrayBuffer());
    live.onstate = (s) => (liveState = s);
    liveState = live.state;
  });
  onDestroy(() => live?.close());
  const drawingLive = $derived(liveState === 'ready' && liveData !== null);

  // The icons labels draw (docs/icons.md), given to the live renderer as
  // they load or change; each time, the label is drawn again.
  let iconsGiven = $state(0);
  $effect(() => {
    void iconset.load();
  });
  $effect(() => {
    const json = JSON.stringify({
      icons: iconset.all,
      unknown: iconset.unknown,
      colors: Object.fromEntries(iconset.palette.map((c) => [c.token, c.light])),
    });
    if (liveState !== 'ready' || !live) return;
    live.setIcons(json);
    iconsGiven = untrack(() => iconsGiven) + 1;
  });

  // What it draws with: the sample data, or the asset previewed.
  $effect(() => {
    const id = previewAsset?.id;
    liveData = null;
    request<PreviewData>('POST', '/templates/preview-data', id ? { asset_id: id } : {}).then(
      (d) => {
        if (previewAsset?.id === id) liveData = d;
      },
      () => {
        // The server's preview says why.
      },
    );
  });

  // Hidden elements are left out of the label drawn while editing, and
  // what is said of those drawn is said of them by their own indices.
  function drawn(): { template: TemplateDoc; shown: number[] } {
    const template = JSON.parse(JSON.stringify(doc)) as TemplateDoc;
    // Drawn as designed, the right way round and level, as the live renderer draws it.
    delete template.print_mirror;
    delete template.print_rotation;
    const shown = template.elements.map((_, i) => i).filter((i) => !editor.hidden.includes(i) && i !== editor.editingText);
    if (shown.length < template.elements.length) template.elements = shown.map((i) => template.elements[i]!);
    return { template, shown };
  }
  const own = (shown: number[], problems: ProblemDetail[]) =>
    problems.map((p) => ({ ...p, path: p.path.replace(/^elements\[(\d+)\]/, (_, k: string) => `elements[${shown[Number(k)] ?? k}]`) }));
  const ownLayouts = (shown: number[], described: { index: number; code?: unknown }[]) =>
    Object.fromEntries(described.flatMap((d) => (d.code ? [[shown[d.index] ?? d.index, d.code as CodeLayout]] : [])));
  /** The size each text was drawn at, by its own index; kept for one being typed, left out of the drawing. */
  function noteSizes(shown: number[], described: { index: number; drawn_font_size?: number }[]) {
    const sizes: Record<number, number> = {};
    for (const d of described) if (d.drawn_font_size) sizes[shown[d.index] ?? d.index] = d.drawn_font_size;
    const typing = editor.editingText;
    if (typing !== null && editor.drawnSizes[typing] !== undefined && sizes[typing] === undefined) sizes[typing] = editor.drawnSizes[typing]!;
    editor.drawnSizes = sizes;
  }

  let liveRound = 0;
  $effect(() => {
    const template = JSON.parse(JSON.stringify(doc)) as TemplateDoc;
    // Hidden elements, and text being typed, are left out of the dots; the
    // renderer still says how they were laid out, as typing needs their size.
    const hidden = [...editor.hidden, ...(editor.editingText !== null ? [editor.editingText] : [])];
    const data = liveData;
    // In the inks of the printer chosen.
    const palette = editor.palette ?? '';
    void iconsGiven;
    if (loading || liveState !== 'ready' || !data || !live) return;
    const all = template.elements.map((_, i) => i);
    const round = ++liveRound;
    const show = (f: Frame, shown: number[]) => {
      frame = f;
      codeLayouts = ownLayouts(shown, f.description?.elements ?? []);
      noteSizes(shown, (f.description?.elements ?? []) as { index: number; drawn_font_size?: number }[]);
    };
    // Frames come in the order they were asked for, so each is shown.
    void live.render(template, data, hidden, palette).then((f) => {
      if (!f || liveState !== 'ready') return;
      previewProblems = f.problems;
      if (!f.problems.length) {
        show(f, all);
        return;
      }
      // What cannot be drawn is drawn without the elements at fault (they
      // are outlined as problems), not left as it was last drawn: a label
      // that has stopped following its elements is worse than one without
      // them.
      const faulty = new Set(f.problems.map((p) => elementIndex(p.path)).filter((i): i is number => i !== null));
      // Asked again only while nothing newer is: a newer request waiting would be dropped for it.
      if (!faulty.size || round !== liveRound) return;
      const shown = all.filter((i) => !faulty.has(i));
      const rest = { ...template, elements: shown.map((i) => template.elements[i]!) };
      const restHidden = hidden.flatMap((i) => (shown.includes(i) ? [shown.indexOf(i)] : []));
      void live?.render(rest, data, restHidden, palette).then((g) => {
        if (g && !g.problems.length && liveState === 'ready' && round === liveRound) show(g, shown);
      });
    });
  });

  // The server renders the preview while the live renderer cannot; ask
  // again shortly after each change. A later change wins: an answer for an
  // earlier one, arriving after it, is dropped.
  let previewRound = 0;
  $effect(() => {
    const { template, shown } = drawn();
    const body = { template, asset_id: previewAsset?.id };
    if (loading || drawingLive) return;
    if (!body.template.id) body.template.id = 'preview';
    const mine = ++previewRound;
    previewStale = true;
    const timer = setTimeout(async () => {
      try {
        const hasCodes = body.template.elements.some((e) => e.type === 'generator' || e.type === 'text');
        const [blob, described] = await Promise.all([
          requestBlob('POST', '/templates/preview', body),
          hasCodes
            ? request<{ elements: { index: number; code?: CodeLayout; drawn_font_size?: number }[] }>('POST', '/templates/preview', { ...body, format: 'json' })
            : Promise.resolve({ elements: [] }),
        ]);
        if (mine !== previewRound || drawingLive) return;
        const url = URL.createObjectURL(blob);
        if (previewURL) URL.revokeObjectURL(previewURL);
        previewURL = url;
        previewProblems = [];
        codeLayouts = ownLayouts(shown, described.elements ?? []);
        noteSizes(shown, described.elements ?? []);
      } catch (err) {
        if (mine !== previewRound) return;
        previewProblems = own(shown, err instanceof ApiError && err.details.length ? err.details : [{ path: '', message: messageOf(err) }]);
      } finally {
        if (mine === previewRound) previewStale = false;
      }
    }, 250);
    return () => clearTimeout(timer);
  });

  /** Adds what a tool adds, in the middle of the label: the toolbox, from the keyboard. */
  function addCentered(tool: Exclude<Tool, 'select'>) {
    let e: TemplateElement;
    if (tool === 'text' || tool === 'code' || tool === 'image' || tool === 'icon') {
      e = newElement(({ text: 'text', code: 'generator', image: 'static_image', icon: 'icon' } as const)[tool], doc, editor.codeType);
      // On the grid, as everything placed is.
      const step = gridStep(doc.units);
      e = { ...e, x: Math.max(0, snap((doc.width - e.width) / 2, step, doc.units)), y: Math.max(0, snap((doc.height - e.height) / 2, step, doc.units)) };
    } else if (tool === 'pen' || tool === 'measure') {
      // They need a pointer: nothing to add from the keyboard.
      return;
    } else {
      e = newShape(tool, doc);
    }
    editor.add(e);
  }

  /** Imports SVG artwork as shapes, fitted into the middle of the label, selected together. */
  async function importSVG(file: File) {
    notice = '';
    if (file.size > 1 << 20) {
      notice = `${file.name} 超过 1 MB。`;
      return;
    }
    try {
      const svg = await file.text();
      const box = { x: doc.width * 0.1, y: doc.height * 0.1, width: doc.width * 0.8, height: doc.height * 0.8 };
      const res = await request<{ elements: TemplateElement[]; skipped: string[] }>('POST', '/templates/import-svg', { svg, box });
      editor.add(...res.elements);
      const n = res.elements.length;
      notice = `已从 ${file.name} 导入 ${n} 个形状。` + (res.skipped.length ? `已忽略：${res.skipped.join('；')}。` : '');
    } catch (err) {
      notice = messageOf(err);
    }
  }

  async function save() {
    error = status = '';
    problems = [];
    saving = true;
    const body = $state.snapshot(editor.doc);
    try {
      // A new template is given its ID by the server.
      let id = routeId;
      if (isNew) {
        id = (await request<{ template: TemplateDoc }>('POST', '/templates', body)).template.id;
      } else {
        await request('PUT', `/templates/${encodeURIComponent(routeId)}`, body);
      }
      saved = JSON.stringify(editor.doc);
      try {
        localStorage.removeItem(draftKey);
      } catch {
        // ignore
      }
      if (isNew) navigate(`/templates/${encodeURIComponent(id)}/edit`, true);
      else status = '已保存。';
    } catch (err) {
      error = messageOf(err);
      if (err instanceof ApiError) problems = err.details;
      const first = problems.map((p) => elementIndex(p.path)).find((i) => i !== null);
      if (first !== undefined && first !== null) editor.selected = [first];
    } finally {
      saving = false;
    }
  }

  // Save as: what is in the editor, unsaved changes too, as a new template,
  // which the editor then opens. This one stays as it was last saved.
  let saveAsDialog = $state<HTMLDialogElement | null>(null);
  let saveAsName = $state('');
  function askSaveAs() {
    templateMenu = null;
    saveAsName = doc.name ? `${doc.name} 副本` : '';
    saveAsDialog?.showModal();
  }
  async function saveAs(event: SubmitEvent) {
    event.preventDefault();
    error = status = '';
    problems = [];
    saving = true;
    const body = { ...$state.snapshot(editor.doc), name: saveAsName.trim() };
    try {
      const id = (await request<{ template: TemplateDoc }>('POST', '/templates', body)).template.id;
      saveAsDialog?.close();
      // The changes went to the copy; none are left here to keep.
      try {
        localStorage.removeItem(draftKey);
      } catch {
        // ignore
      }
      saved = JSON.stringify(editor.doc);
      navigate(`/templates/${encodeURIComponent(id)}/edit`);
    } catch (err) {
      saveAsDialog?.close();
      error = messageOf(err);
      if (err instanceof ApiError) problems = err.details;
      const first = problems.map((p) => elementIndex(p.path)).find((i) => i !== null);
      if (first !== undefined && first !== null) editor.selected = [first];
    } finally {
      saving = false;
    }
  }

  let canvas = $state<ReturnType<typeof Canvas> | null>(null);

  function typing(target: EventTarget | null): boolean {
    return target instanceof Element && Boolean(target.closest('input, textarea, select, [contenteditable]'));
  }

  // The shortcuts: few, and standard (#54).
  function keydown(event: KeyboardEvent) {
    if (loading) return;
    const mod = event.ctrlKey || event.metaKey;
    if (mod && !event.shiftKey && !event.altKey && event.key.toLowerCase() === 's') {
      // Saves, as everywhere, not the page: from a field too, with what was
      // typed in it, which it takes as it is left.
      event.preventDefault();
      const field = typing(event.target) ? (event.target as HTMLElement) : null;
      field?.blur();
      // As the button: not while saving, which would save a new one twice.
      if (!saving && (dirty || isNew)) void save();
      field?.focus();
      return;
    }
    if (typing(event.target)) return;
    const key = event.key.toLowerCase();
    if (mod && key === 'z') {
      event.preventDefault();
      if (event.shiftKey) editor.redo();
      else editor.undo();
    } else if (mod && event.key === 'Enter') {
      // Krita's action search.
      event.preventDefault();
      searching = true;
    } else if (mod && key === 'a') {
      event.preventDefault();
      if (event.shiftKey) editor.deselect();
      else editor.selectAll();
    } else if (event.key === 'Escape') {
      if (canvas?.cancel()) event.preventDefault();
      else editor.deselect();
    } else if (event.key === 'Enter' && canvas?.finish()) {
      event.preventDefault();
    } else if ((event.key === 'Delete' || event.key === 'Backspace') && canvas?.deletePoint()) {
      // Editing points: the chosen point comes off.
      event.preventDefault();
    } else if ((event.key === 'Delete' || event.key === 'Backspace') && !mod && editor.selected.length) {
      // As in Krita, Inkscape and Figma: what is selected comes off.
      event.preventDefault();
      editor.remove();
    } else if (event.key === 'Tab' && !mod && !event.shiftKey && !event.altKey && (document.activeElement === document.body || !document.activeElement)) {
      // Tab with nothing focused: everything but the label, hidden or shown.
      event.preventDefault();
      setCanvasOnly(!editor.canvasOnly);
    } else if (!mod && !event.altKey && zoomKey(event.key)) {
      event.preventDefault();
    } else if (event.key.startsWith('Arrow') && editor.selected.length && !mod) {
      const base = gridStep(doc.units);
      const step = event.altKey ? base / 10 : base;
      const by = event.shiftKey ? base * 10 : step;
      const moves: Record<string, [number, number]> = { ArrowLeft: [-by, 0], ArrowRight: [by, 0], ArrowUp: [0, -by], ArrowDown: [0, by] };
      const [dx, dy] = moves[event.key] ?? [0, 0];
      event.preventDefault();
      editor.begin('移动');
      editor.doc.elements = moveElements(doc, editor.selected, editor.elements(), dx, dy, step);
    }
  }

  // The zoom keys, as in Krita: + and - toward the pointer, 1 for 100%, 2
  // to fit the label, 3 to fit its width, and 0 between fitting and the
  // zoom before.
  function zoomKey(key: string): boolean {
    const at = editor.pointer && canvas ? canvas.viewportPoint(editor.pointer.x, editor.pointer.y) : undefined;
    switch (key) {
      case '+':
      case '=':
        editor.zoomStep(true, ...(at ?? []));
        return true;
      case '-':
        editor.zoomStep(false, ...(at ?? []));
        return true;
      case '1':
        editor.setZoom(100, ...(at ?? []));
        return true;
      case '2':
        editor.fit();
        return true;
      case '3':
        editor.fitWidth();
        return true;
      case '0':
        editor.toggleFit();
        return true;
    }
    return false;
  }

  // Print size follows the screen the window is on: moved to another, or
  // its pixel ratio changed, it takes that screen's calibration.
  onMount(() => {
    const update = () => (editor.screen = screenKey());
    let query: MediaQueryList | null = null;
    const watch = () => {
      query?.removeEventListener('change', onChange);
      query = window.matchMedia?.(`(resolution: ${window.devicePixelRatio || 1}dppx)`) ?? null;
      query?.addEventListener('change', onChange);
    };
    const onChange = () => {
      update();
      watch();
    };
    watch();
    window.addEventListener('resize', update);
    return () => {
      window.removeEventListener('resize', update);
      query?.removeEventListener('change', onChange);
    };
  });

  // The clipboard: elements, as the editor writes them, or SVG artwork.
  function copying(event: ClipboardEvent) {
    if (typing(event.target) || !editor.selected.length || !event.clipboardData) return;
    event.preventDefault();
    event.clipboardData.setData('text/plain', editor.copy());
  }
  function pasting(event: ClipboardEvent) {
    if (typing(event.target)) return;
    const text = event.clipboardData?.getData('text/plain') ?? '';
    if (!text) return;
    event.preventDefault();
    if (/<svg[\s>]/.test(text)) void importSVG(new File([text], '剪贴板', { type: 'image/svg+xml' }));
    else editor.paste(text);
  }

  // Every action the editor has, for the action search: those that can be
  // taken now, named as their buttons and menus name them.
  let searching = $state(false);
  const alignNames: Record<Alignment, string> = {
    left: '左边缘对齐',
    center: '水平居中对齐',
    right: '右边缘对齐',
    top: '上边缘对齐',
    middle: '垂直居中对齐',
    bottom: '下边缘对齐',
  };
  const alignName = (a: Alignment) => alignNames[a];
  function commands(): Command[] {
    const any = editor.selected.length > 0;
    const several = editor.selected.length > 1;
    const single = editor.single;
    const grouped = several && editor.selected.every((i) => doc.elements[i]?.group && doc.elements[i]?.group === doc.elements[editor.selected[0]!]?.group);
    const all: (Command | false | null)[] = [
      ...(Object.keys(toolNames) as Tool[])
        .filter((t) => t !== 'path')
        .map((t) => ({ name: `${toolNames[t]}工具`, keywords: '工具 绘制 添加', run: () => (editor.tool = t) })),
      { name: '添加 NFC 标记', keywords: 'nfc 标签 非接触 符号 标记 添加', run: () => editor.add(newNFCMark(doc)) },
      { name: '保存', run: () => void save() },
      { name: '另存为…', keywords: '副本 复制 克隆 新建 模板', run: askSaveAs },
      editor.canUndo && { name: '撤销', keys: 'Ctrl+Z', run: () => editor.undo() },
      editor.canRedo && { name: '重做', keys: 'Ctrl+Shift+Z', run: () => editor.redo() },
      { name: '全选', keys: 'Ctrl+A', run: () => editor.selectAll() },
      any && { name: '取消选择', keywords: '取消选择', keys: 'Ctrl+Shift+A', run: () => editor.deselect() },
      any && { name: '复制', keys: 'Ctrl+C', run: () => void navigator.clipboard?.writeText(editor.copy()).catch(() => {}) },
      !isNew && { name: '复制 ID', keywords: 'api 标识符 模板', run: () => void copyID() },
      { name: '粘贴', keys: 'Ctrl+V', run: () => canvas?.paste() },
      any && { name: '删除', keywords: '移除 清除', keys: 'Delete', run: () => editor.remove() },
      several && !grouped && { name: '编组', run: () => editor.group() },
      grouped && { name: '取消编组', run: () => editor.ungroup() },
      any && { name: editor.selected.every((i) => doc.elements[i]?.locked) ? '解锁' : '锁定', run: () => editor.lockSelected() },
      any && { name: '置于顶层', keywords: '上移 顶层 堆叠顺序', run: () => editor.restack('front') },
      any && { name: '上移一层', keywords: '上移 堆叠顺序', run: () => editor.restack('forward') },
      any && { name: '下移一层', keywords: '下移 堆叠顺序', run: () => editor.restack('backward') },
      any && { name: '置于底层', keywords: '下移 底层 堆叠顺序', run: () => editor.restack('back') },
      any && { name: '向左旋转 90°', keywords: '旋转', run: () => editor.turn(-90) },
      any && { name: '向右旋转 90°', keywords: '旋转', run: () => editor.turn(90) },
      any && { name: '水平翻转', keywords: '镜像 水平', run: () => editor.flip(true) },
      any && { name: '垂直翻转', keywords: '镜像 垂直', run: () => editor.flip(false) },
      single?.type === 'shape' && (single.shape === 'polygon' || single.shape === 'path') && { name: '编辑节点', keywords: '节点', run: () => (editor.editingPoints = editor.selected[0]!) },
      ...(['left', 'center', 'right', 'top', 'middle', 'bottom'] as Alignment[]).flatMap((a) => [
        several && { name: alignName(a), keywords: '对齐 排列', run: () => editor.arrange({ align: a }, false) },
        any && { name: `${alignName(a)}（以标签为基准）`, keywords: '对齐 排列', run: () => editor.arrange({ align: a }, true) },
      ]),
      editor.selected.length > 2 && { name: '横向均匀分布', keywords: '均匀分布 间距 排列', run: () => editor.arrange({ distribute: 'across' }, false) },
      editor.selected.length > 2 && { name: '纵向均匀分布', keywords: '均匀分布 间距 排列', run: () => editor.arrange({ distribute: 'down' }, false) },
      { name: '放大', keys: '+', run: () => editor.zoomStep(true) },
      { name: '缩小', keys: '-', run: () => editor.zoomStep(false) },
      { name: '缩放至 100%', keywords: '实际 点阵 像素', keys: '1', run: () => editor.setZoom(100) },
      { name: '适应标签', keywords: '缩放 视图', keys: '2', run: () => editor.fit() },
      { name: '适应宽度', keywords: '缩放 视图', keys: '3', run: () => editor.fitWidth() },
      { name: editor.printSize ? '显示点阵（而非打印尺寸）' : '显示打印尺寸', keywords: '缩放 实际 物理尺寸', run: () => editor.setPrintSize(!editor.printSize) },
      { name: editor.canvasOnly ? '显示面板' : '仅显示标签', keywords: '仅画布 全屏', keys: 'Tab', run: () => setCanvasOnly(!editor.canvasOnly) },
      { name: editor.guidesShown ? '隐藏参考线' : '显示参考线', run: () => editor.setGuidesShown(!editor.guidesShown) },
      { name: editor.guidesLocked ? '解锁参考线' : '锁定参考线', run: () => editor.setGuidesLocked(!editor.guidesLocked) },
      ...(['grid', 'guides', 'elements', 'label'] as const).map((what) => ({
        name: `${editor.snapTo[what] ? '停止吸附到' : '吸附到'}${{ grid: '网格', guides: '参考线', elements: '其他元素', label: '标签' }[what]}`,
        keywords: '吸附',
        run: () => editor.setSnap(what, !editor.snapTo[what]),
      })),
      { name: editor.snapAngles ? '停止将旋转吸附到 45°' : '将旋转吸附到 45°', keywords: '吸附 旋转 角度', run: () => editor.setSnapAngles(!editor.snapAngles) },
      { name: '向左旋转标签', keywords: '旋转 方向 模板', run: () => editor.apply(turnTemplate(doc, false), '向左旋转标签') },
      { name: '向右旋转标签', keywords: '旋转 方向 模板', run: () => editor.apply(turnTemplate(doc, true), '向右旋转标签') },
    ];
    return all.filter((c): c is Command => Boolean(c));
  }

  // The template's menu, as a drawing program's main menu: what concerns
  // the template rather than what is on it.
  let templateMenu = $state<{ x: number; y: number } | null>(null);
  function openTemplateMenu(event: MouseEvent) {
    if (templateMenu) return void (templateMenu = null);
    const r = (event.currentTarget as HTMLElement).getBoundingClientRect();
    templateMenu = { x: r.left, y: r.bottom + 2 };
  }
  const templateMenuItems = $derived<MenuItem[]>([
    // As a drawing program's File menu has it.
    { label: '另存为…', run: askSaveAs, disabled: saving },
    'separator',
    // The API names a template by its ID (#171), which it has once saved.
    { label: '复制 ID', run: () => void copyID(), disabled: isNew },
    'separator',
    { label: '查找操作…（Ctrl+Enter）', run: () => (searching = true) },
  ]);
  async function copyID() {
    error = status = '';
    try {
      await navigator.clipboard.writeText(doc.id);
      status = `已复制 ${doc.name || '此模板'} 的 ID。`;
    } catch {
      // Not allowed, or no clipboard here: it can still be copied from this.
      error = `无法复制 ID。ID 为 ${doc.id}。`;
    }
  }

  // Canvas-only mode, and the message saying how to leave it, which fades.
  let showLeaveHint = $state(false);
  let hintTimer: ReturnType<typeof setTimeout> | undefined;
  function setCanvasOnly(on: boolean) {
    editor.canvasOnly = on;
    clearTimeout(hintTimer);
    showLeaveHint = on;
    if (on) hintTimer = setTimeout(() => (showLeaveHint = false), 2500);
  }
  onDestroy(() => clearTimeout(hintTimer));

  const summaries = $derived(panelSummaries(editor.doc, editor.selected, editor.changes.done.length));

  // The panels' width, dragged by their edge (or moved with the arrow keys
  // there), within what leaves the canvas room, and remembered.
  let panelsWant = $state(storedPanels());
  let rowWidth = $state(0);
  let toolboxWidth = $state(0);
  const panelsWidth = $derived(rowWidth ? clampPanels(panelsWant, rowWidth - toolboxWidth) : panelsWant);
  let resizing: { x: number; width: number } | null = $state(null);
  function setPanels(width: number) {
    panelsWant = clampPanels(width, rowWidth ? rowWidth - toolboxWidth : Infinity);
    storePanels(panelsWant);
  }
  function resizeDown(event: PointerEvent) {
    if (event.button !== 0) return;
    event.preventDefault();
    (event.currentTarget as Element).setPointerCapture(event.pointerId);
    resizing = { x: event.clientX, width: panelsWidth };
  }
  function resizeMove(event: PointerEvent) {
    // Dragged left, the panels grow: they are on the right.
    if (resizing) panelsWant = clampPanels(resizing.width + resizing.x - event.clientX, rowWidth - toolboxWidth);
  }
  function resizeUp() {
    if (!resizing) return;
    resizing = null;
    storePanels(panelsWant);
  }
  function resizeKey(event: KeyboardEvent) {
    const step = event.shiftKey ? 64 : 16;
    const to = { ArrowLeft: panelsWidth + step, ArrowRight: panelsWidth - step, Home: 0, End: Infinity }[event.key];
    if (to === undefined) return;
    // Not also a nudge of what is selected.
    event.preventDefault();
    event.stopPropagation();
    setPanels(to);
  }

  const title = $derived(isNew ? '新建模板' : doc.name || routeId);
</script>

<svelte:window onkeydown={keydown} oncopy={copying} onpaste={pasting} />

{#if loading}
  <p role="status" class="p-4 text-sm text-zinc-600 dark:text-zinc-400">正在加载…</p>
{:else}
  <!-- On a phone, the parts stack and the page scrolls: tools, label, panels. -->
  <div data-dense class="flex flex-col bg-white text-zinc-900 md:h-full dark:bg-zinc-950 dark:text-zinc-100">
    <!-- Canvas only hides the rest, keeping it as it was, not removing it. -->
    <div class="contents" hidden={editor.canvasOnly}>
      <div class="flex h-11 shrink-0 items-center gap-2 border-b border-zinc-200 px-2 dark:border-zinc-800">
        <nav aria-label="面包屑导航"><a class="text-sm hover:underline" href="/templates">模板</a></nav>
        <span aria-hidden="true" class="text-zinc-400">/</span>
        <h1 class="min-w-0 truncate text-sm font-semibold">{title}</h1>
        {#if dirty}<span class="shrink-0 text-xs text-zinc-600 dark:text-zinc-400">有未保存的更改</span>{/if}
        <div class="ml-auto flex items-center gap-0.5">
          <button type="button" class="icon-btn" aria-label="撤销" title="撤销 (Ctrl+Z)" disabled={!editor.canUndo} onclick={() => editor.undo()}><Icon name="undo" size={16} /></button>
          <button type="button" class="icon-btn" aria-label="重做" title="重做 (Ctrl+Shift+Z)" disabled={!editor.canRedo} onclick={() => editor.redo()}><Icon name="redo" size={16} /></button>
          <button type="button" class="icon-btn" aria-label="仅画布" title="隐藏除标签外的所有内容 (Tab)" onclick={() => setCanvasOnly(true)}><Icon name="expand" size={16} /></button>
          <!-- Pressed while open, it closes the menu, rather than the press outside closing it and the click opening it again. -->
          <button
            type="button"
            class="icon-btn"
            aria-label="模板菜单"
            title="模板菜单"
            aria-haspopup="menu"
            aria-expanded={templateMenu !== null}
            onpointerdown={(e) => templateMenu && e.stopPropagation()}
            onclick={openTemplateMenu}><Icon name="menu" size={16} /></button
          >
          <button type="button" class="btn-primary ml-2 px-3 py-1" onclick={save} disabled={saving || (!dirty && !isNew)}>{saving ? '正在保存…' : '保存'}</button>
        </div>
      </div>

      {#if draft || error || status || notice || generalProblems.length}
        <div class="shrink-0 space-y-1 border-b border-zinc-200 px-3 py-1.5 text-xs dark:border-zinc-800">
          {#if draft}
            <div class="flex flex-wrap items-center gap-2 text-amber-900 dark:text-amber-200" role="status">
              此浏览器保留了 {new Date(draft.at).toLocaleString()} 的未保存更改。
              <button type="button" class="btn-sm" onclick={restoreDraft}>恢复这些更改</button>
              <button type="button" class="btn-sm" onclick={discardDraft}>放弃这些更改</button>
            </div>
          {/if}
          {#if error}<p class="error-text text-xs" role="alert">{error}</p>{/if}
          {#if status}<p class="text-green-700 dark:text-green-400" role="status">{status}</p>{/if}
          {#if notice}<p role="status">{notice}</p>{/if}
          {#if generalProblems.length}
            <div role="alert">
              {#each generalProblems as p (p.message)}<p class="error-text text-xs">{p.message}</p>{/each}
            </div>
          {/if}
        </div>
      {/if}

      <OptionsBar {generators} {placeholderList} />
    </div>

    <div bind:clientWidth={rowWidth} class="flex min-h-0 flex-1 flex-col md:flex-row {resizing ? 'cursor-col-resize select-none' : ''}">
      <aside bind:offsetWidth={toolboxWidth} hidden={editor.canvasOnly} class="relative shrink-0 overflow-y-auto overscroll-contain border-b border-zinc-200 bg-zinc-50 md:border-r md:border-b-0 dark:border-zinc-800 dark:bg-zinc-900" aria-label="工具箱">
          <Toolbox onadd={addCentered} onimport={importSVG} />
      </aside>
      <div class="relative h-[55dvh] min-w-0 md:h-auto md:flex-1">
        <Canvas
          bind:this={canvas}
          frame={drawingLive ? frame : null}
          {previewURL}
          {previewStale}
          {problemElements}
          area={printArea}
          generatorType={editor.codeType}
          onfile={importSVG}
          {codeLayouts}
        />
        {#if editor.canvasOnly}
          <button
            type="button"
            class="absolute top-2 right-2 rounded bg-zinc-900/70 px-2 py-1 text-xs text-white transition-opacity duration-500 hover:opacity-100 focus:opacity-100 {showLeaveHint ? 'opacity-100' : 'opacity-0'}"
            onclick={() => setCanvasOnly(false)}>仅画布模式。按 Tab 或点击此处显示全部内容。</button
          >
        {/if}
      </div>
      <!-- The panels' edge: dragged to give them, or the canvas, more room; double-clicked, as they came. -->
      <div hidden={editor.canvasOnly} class="relative hidden w-0 md:block">
        <!-- A focusable separator is a widget, the window splitter of WAI-ARIA, which the linter does not know. -->
        <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
        <div
          role="separator"
          aria-orientation="vertical"
          aria-label="调整面板宽度"
          aria-controls="editor-panels"
          aria-valuemin={PANELS_MIN}
          aria-valuemax={PANELS_MAX}
          aria-valuenow={panelsWidth}
          tabindex="0"
          title="拖动以调整面板宽度；双击以重置"
          class="absolute inset-y-0 -left-1 z-10 w-2 cursor-col-resize touch-none outline-none hover:bg-sky-500/40 focus-visible:bg-sky-500/60 {resizing ? 'bg-sky-500/60' : ''}"
          onpointerdown={resizeDown}
          onpointermove={resizeMove}
          onpointerup={resizeUp}
          onpointercancel={resizeUp}
          ondblclick={() => setPanels(PANELS_DEFAULT)}
          onkeydown={resizeKey}
        ></div>
      </div>
      <aside id="editor-panels" hidden={editor.canvasOnly} style:--panels-width="{panelsWidth}px" class="relative w-full shrink-0 border-t border-zinc-200 md:w-(--panels-width) md:overflow-y-auto md:overscroll-contain md:border-t-0 md:border-l bg-white dark:border-zinc-800 dark:bg-zinc-950" aria-label="面板">
          <Dock
            panels={[
              // Layers above Properties, which grows as something is
              // selected, so the list does not move under the pointer.
              { id: 'overview', title: '概览', content: overview },
              { id: 'layers', title: '图层', summary: summaries.layers, content: layers },
              { id: 'properties', title: '属性', summary: summaries.properties, content: properties },
              { id: 'arrange', title: '排列', content: arrange },
              { id: 'history', title: '历史记录', summary: summaries.history, content: history },
              { id: 'grid', title: '网格和参考线', summary: summaries.grid, content: gridAndGuides },
              { id: 'label', title: '标签', summary: summaries.label, content: label },
              { id: 'printer', title: '打印机', content: printer },
              { id: 'preview', title: '预览数据', content: preview },
            ]}
          />
      </aside>
    </div>

    <div class="contents" hidden={editor.canvasOnly}><StatusBar {liveState} /></div>
  </div>
  <dialog bind:this={saveAsDialog} class="m-auto rounded-lg border border-zinc-300 bg-white p-4 text-sm text-zinc-900 backdrop:bg-black/40 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-100" aria-labelledby="save-as-heading">
    <form class="space-y-3" onsubmit={saveAs}>
      <h2 id="save-as-heading" class="font-semibold">另存为新模板</h2>
      <p class="max-w-sm text-xs text-zinc-600 dark:text-zinc-400">
        编辑器当前显示的内容（包括尚未保存的更改）将成为一个新模板，并在此处打开。{isNew ? '' : `“${doc.name}”保持为上次保存时的状态。`}
      </p>
      <label class="block text-xs" for="save-as-name">
        副本名称
        <input id="save-as-name" class="input-sm mt-1 w-full" bind:value={saveAsName} required />
      </label>
      <div class="flex gap-2">
        <button type="submit" class="btn-sm" disabled={saving}>保存副本</button>
        <button type="button" class="btn-sm" onclick={() => saveAsDialog?.close()}>取消</button>
      </div>
    </form>
  </dialog>
  {#if templateMenu}
    <ContextMenu x={templateMenu.x} y={templateMenu.y} label="模板" items={templateMenuItems} onclose={() => (templateMenu = null)} />
  {/if}
  {#if searching}
    <CommandSearch commands={commands()} onclose={() => (searching = false)} />
  {/if}
{/if}

{#snippet overview()}
  <OverviewPanel frame={drawingLive ? frame : null} {previewURL} />
{/snippet}
{#snippet properties()}
  <PropertiesPanel {generators} {placeholderList} {problemsFor} {codeLayouts} />
{/snippet}
{#snippet layers()}
  <LayersPanel {problemElements} frame={drawingLive ? frame : null} />
{/snippet}
{#snippet gridAndGuides()}
  <GridPanel />
{/snippet}
{#snippet history()}
  <HistoryPanel />
{/snippet}
{#snippet arrange()}
  <ArrangePanel />
{/snippet}
{#snippet label()}
  <LabelPanel problems={labelProblems} frame={drawingLive ? frame : null} {previewURL} />
{/snippet}
{#snippet printer()}
  <PrinterPanel assetId={previewAsset?.id} templateId={routeId} onfit={(a) => (printArea = a)} />
{/snippet}
{#snippet preview()}
  <PreviewPanel bind:asset={previewAsset} {isNew} {dirty} />
{/snippet}
