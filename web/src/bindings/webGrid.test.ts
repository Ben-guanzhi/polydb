import { describe, it, expect } from 'vitest';
import { mapCell, mapPage, mapChunk, newGridChunkState } from './webGrid';
import type { ResultColumn, Value } from '../api';

describe('web grid binding (TableDataView 网格形状映射)', () => {
  it('mapCell 映射基本类型（纯形状转换）', () => {
    expect(mapCell('name', null).isNull).toBe(true);
    expect(mapCell('name', { stringValue: 'alice' }).text).toBe('alice');
    expect(mapCell('age', { intValue: '42' }).text).toBe('42');
    expect(mapCell('age', { doubleValue: 3.14 }).text).toBe('3.14');
    expect(mapCell('flag', { boolValue: true }).text).toBe('true');
  });

  it('mapCell 处理内联 $blob 形状（spec §5.1）', () => {
    const blob = { $blob: { len: 1024, base64: 'abc' } } as Value;
    const cell = mapCell('img', blob);
    expect(cell.text).toBe('<blob 1024 bytes>');
    expect(cell.kind).toBe('bytes');
  });

  it('mapCell 处理聚合对象为 JSON 序列化（纯形状转换）', () => {
    const obj = { nested: { a: 1 }, list: [1, 2] } as unknown as Value;
    const cell = mapCell('meta', obj);
    expect(cell.kind).toBe('other');
    expect(typeof cell.text).toBe('string');
  });

  it('mapCell 空对象/空值归 empty', () => {
    expect(mapCell('empty', {}).kind).toBe('empty');
  });

  it('mapPage 映射整页网格（列主键 + 行 + hasMore）', () => {
    const columns: ResultColumn[] = [
      { name: 'id', type: 'int' },
      { name: 'name', type: 'string' },
    ];
    const rows: Value[][] = [
      [{ intValue: '1' }, { stringValue: 'alice' }],
      [{ intValue: '2' }, { stringValue: 'bob' }],
    ];
    const view = mapPage({ columns, rows, isPrimaryKeyColumns: ['id'] });
    expect(view.columns).toHaveLength(2);
    expect(view.columns[0].isPrimaryKey).toBe(true);
    expect(view.columns[1].isPrimaryKey).toBe(false);
    expect(view.rows).toHaveLength(2);
    expect(view.rows[0][0].text).toBe('1');
    expect(view.rows[0][0].kind).toBe('int');
    expect(view.rows[0][1].text).toBe('alice');
    expect(view.hasMore).toBe(true);
  });

  // ===== 增量行映射（v3 #12）=====
  it('mapChunk 流式映射跨块行，首块带列后续忽略', () => {
    const columns: ResultColumn[] = [
      { name: 'id', type: 'int' },
      { name: 'name', type: 'string' },
    ];
    const state = newGridChunkState();
    let pushed = 0;
    const sink = (rows: any[][]) => { pushed += rows.length; };
    const r1 = mapChunk(state, {
      columns,
      isPrimaryKeyColumns: ['id'],
      rows: [[{ intValue: '1' }, { stringValue: 'alice' }]],
    }, sink);
    expect(r1).toBeNull();
    const r2 = mapChunk(state, {
      columns: [{ name: 'other', type: 'string' }], // 中途换列必须被忽略
      rows: [[{ intValue: '2' }, { stringValue: 'bob' }]],
      done: true,
    }, sink);
    expect(r2).toBeNull();
    expect(state.rows).toBe(2);
    expect(state.done).toBe(true);
    expect(pushed).toBe(2);
    expect(state.columns.map((c) => c.name)).toEqual(['id', 'name']);
  });

  it('mapChunk 首块缺列返回错误（不猜）', () => {
    const state = newGridChunkState();
    const err = mapChunk(state, { rows: [[{ intValue: '1' }]] }, () => {});
    expect(err).toBeInstanceOf(Error);
    expect(state.seenFirst).toBe(false);
  });

  it('mapChunk sink 拒绝时停止推送', () => {
    const columns: ResultColumn[] = [{ name: 'id', type: 'int' }];
    const state = newGridChunkState();
    mapChunk(state, { columns, rows: [[{ intValue: '1' }]] }, () => false);
    expect(state.rows).toBe(0);
  });
});
