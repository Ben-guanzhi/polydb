/**
 * 本模块是 L3 Web 渲染栈薄绑定（polydb/web 专用），代码与 `bindings/web` 保持一致
 * （纯形状映射原语，无业务逻辑，见 `bindings/README-layer.md` 红线）。
 *
 * 作用：把服务端表数据浏览结果（表数据浏览：列名 + 按列索引的 Value 行数组 + 分页标记）
 * 映射为前端网格视图形状（GridView），由 TableDataView 消费视图形状渲染。
 * 不实现 SQL/分页/风险等业务逻辑——网格数据来自 L2 服务端查询结果（api.browseRows），
 * 本模块只做形状转换。
 */

import type { ResultColumn, Value } from '../api';

// Value 的可能形态（含内联 $blob 对象形状，见 spec/encoding.md §5.1）。
interface ValueShape {
  nullValue?: string;
  stringValue?: string;
  intValue?: string;
  uintValue?: string;
  doubleValue?: number;
  boolValue?: boolean;
  bytesValue?: Uint8Array;
  $blob?: { len: number; base64?: string; ref?: string };
  [key: string]: unknown;
}

// 网格列视图形状（来自 Web 绑定纯形状映射）
export interface ColumnView {
  name: string;
  type: string;
  width: number;
  isPrimaryKey: boolean;
}

// 网格单元格视图形状
export interface CellView {
  text: string;
  isNull?: boolean;
  kind: CellKind;
}

// 网格单元格值来源类型
export type CellKind =
  | "null"
  | "string"
  | "int"
  | "float"
  | "bool"
  | "time"
  | "bytes"
  | "other"
  | "empty";

// 网格渲染视图形状
export interface GridView {
  columns: Array<ColumnView>;
  rows: Array<Array<CellView>>;
  hasMore: boolean;
}

// 服务端网格列（来自 api/index.ts 的 ResultColumn，仅取展示字段）
export interface ServerColumn {
  name: string;
  type: string;
  isPrimaryKey: boolean;
}

// 服务端网格行（列名 → 值），由列索引映射得到
export type ServerRow = Record<string, Value | null>;

// mapPage 把服务端表数据浏览结果映射为前端网格视图形状（纯形状映射，无业务逻辑）。
// columns: 服务端列名与类型；rows: 按列索引的行数组；isPrimaryKeyColumns: 主键列名列表。
export function mapPage(
  input: { columns: ResultColumn[]; rows: Value[][]; isPrimaryKeyColumns?: string[] },
): GridView {
  const columns: ServerColumn[] = input.columns.map((c) => ({
    name: c.name,
    type: c.type,
    isPrimaryKey: input.isPrimaryKeyColumns?.includes(c.name) ?? false,
  }));
  // 列名 → 索引，服务端行按列索引取值
  const indexOf = new Map<string, number>();
  input.columns.forEach((c, i) => indexOf.set(c.name, i));
  const rows = input.rows.map((row) => {
    const rowMap: ServerRow = {};
    const colNames = input.columns.map((c) => c.name);
    colNames.forEach((name, i) => {
      rowMap[name] = row[i] ?? null;
    });
    return rowMap;
  });
  return {
    columns: columns.map((col) => ({
      name: col.name,
      type: col.type,
      width: 0, // 宽度由渲染端按字体核算
      isPrimaryKey: col.isPrimaryKey,
    })),
    rows: rows.map(mapRow),
    hasMore: input.rows === undefined ? false : true,
  };
}

// mapRow 把一行服务端值（按列名索引）映射为单元格视图（纯形状映射）。
export function mapRow(row: ServerRow): Array<CellView> {
  return Object.keys(row).map((name) => mapCell(name, row[name] ?? null));
}

// mapCell 把单个单元格值映射为视图（纯形状映射）。
export function mapCell(name: string, v: Value | null): CellView {
  if (v === null || v === undefined) {
    return { text: "", isNull: true, kind: "null" };
  }
  // Value 的原始形态（null/boolean/number/string）直接按类型映射
  if (typeof v === 'boolean') {
    return { text: String(v), isNull: false, kind: "bool" };
  }
  if (typeof v === 'number') {
    return { text: String(v), isNull: false, kind: 'float' };
  }
  if (typeof v === 'string') {
    return { text: v, isNull: false, kind: 'string' };
  }
  // Value 为嵌套对象（可能含内联 $blob 形状，见 spec/encoding.md §5.1）。
  const obj = v as ValueShape;
  if (obj && typeof obj === 'object' && typeof obj['$blob'] === 'object' && obj['$blob'] !== null
    && 'len' in obj['$blob']) {
    // spec/encoding.md §5.1 内联 $blob 形状（网格展示形态，纯形状转换；base64/ref 可选）
    return { text: `<blob ${obj['$blob'].len} bytes>`, isNull: false, kind: 'bytes' };
  }
  if (obj && (obj.intValue !== undefined || obj.uintValue !== undefined)) {
    const intVal = obj.intValue ?? obj.uintValue;
    return { text: formatInt(intVal ?? ""), isNull: false, kind: "int" };
  }
  if (obj && obj.doubleValue !== undefined) {
    return { text: String(obj.doubleValue), isNull: false, kind: 'float' };
  }
  if (obj && typeof obj.boolValue === 'boolean') {
    return { text: String(obj.boolValue), isNull: false, kind: "bool" };
  }
  if (obj && typeof obj.stringValue === 'string') {
    return { text: obj.stringValue, isNull: false, kind: 'string' };
  }
  if (Array.isArray(obj)) {
    // 数组值按 JSON 序列化展示（纯形状转换）
    try {
      return { text: JSON.stringify(obj), isNull: false, kind: 'other' };
    } catch {
      return { text: String(obj), isNull: false, kind: 'other' };
    }
  }
  if (obj && Object.keys(obj).length > 0) {
    // 聚合对象按 JSON 序列化展示（纯形状转换，不做业务解析）
    try {
      return { text: JSON.stringify(obj), isNull: false, kind: 'other' };
    } catch {
      return { text: String(obj), isNull: false, kind: 'other' };
    }
  }
  return { text: '', isNull: true, kind: 'empty' };
}

// formatInt 把字符串数字格式化为展示文本（纯数值格式化，无业务逻辑）：
// intValue/uintValue 已是展示用的数字字符串，直接归一化（去符号前缀），保留原数值。
export function formatInt(n: string): string {
  if (n === "") return "0";
  let s = n;
  if (s.startsWith("-")) s = s.slice(1);
  return s === "" ? "0" : s;
}

// ===== 增量行映射原语（v3 #10/#12）：MapChunk / RowSink =====
//
// 与 mapPage 的关系：纯新增。mapPage 映射整页（browseRows 一次返回全页）；
// mapChunk 映射流式到达的块（streamExecute + 协议 v2 chunk 帧）。
// 不消费新 API 的调用方零影响。
//
// 五绑定对称语义：首块带列形状，后续块列形状被忽略（中途换列会让已渲染行
// 错位）；sink 错误停止推送；失败不计行数。

export interface GridChunk {
  // 列形状只在首块有意义，且必须非空——没有列的映射结果无法被渲染端对齐。
  columns?: ResultColumn[];
  isPrimaryKeyColumns?: string[];
  rows: Value[][];
  done?: boolean;
}

export interface GridChunkState {
  columns: Array<ColumnView>;
  rows: number;
  done: boolean;
  seenFirst: boolean;
}

export function newGridChunkState(): GridChunkState {
  return { columns: [], rows: 0, done: false, seenFirst: false };
}

// GridChunkSink 接收一批已映射的行。返回 false 表示消费方拒绝，流应停止。
export type GridChunkSink = (rows: Array<Array<CellView>>) => boolean | void;

// mapChunk 把一块服务端流式结果映射为网格视图行并推给 sink。
// 首块缺列时返回 error（不猜、不沿用）；后续块的 columns 一律忽略，
// 与 Go/Rust/web 绑定严格对齐。
export function mapChunk(state: GridChunkState, chunk: GridChunk, sink: GridChunkSink): Error | null {
  if (!state || !sink) return new Error("bindings/web: missing state or sink");
  if (!state.seenFirst) {
    if (!chunk.columns || chunk.columns.length === 0) {
      return new Error("bindings/web: first chunk must carry columns");
    }
    state.columns = chunk.columns.map((c) => ({
      name: c.name,
      type: c.type,
      width: 0,
      isPrimaryKey: chunk.isPrimaryKeyColumns?.includes(c.name) ?? false,
    }));
    state.seenFirst = true;
  }
  if (!chunk.rows || chunk.rows.length === 0) {
    if (chunk.done) state.done = true;
    return null;
  }
  const colNames = state.columns.map((c) => c.name);
  const mapped = chunk.rows.map((row) => {
    const rowMap: ServerRow = {};
    colNames.forEach((name, i) => { rowMap[name] = row[i] ?? null; });
    return mapRow(rowMap);
  });
  if (sink(mapped) === false) return null; // sink 拒绝：停止，不计行数
  state.rows += mapped.length;
  if (chunk.done) state.done = true;
  return null;
}
