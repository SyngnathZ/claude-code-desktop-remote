import { create } from 'zustand';
import type { LiveRow, SlimSession } from '../api/types';
import { ignoreMark, type Ignored } from './ignore-rule';
import { local } from './local';

const KEY = 'ccdr.ignored', KEEP = 30 * 24 * 3600 * 1000;
type Marks = Readonly<Record<string, Ignored>>;

const valid = (m: unknown): m is Ignored => !!m && typeof m === 'object'
  && ['at', 'turns', 'since'].every(k => typeof (m as Record<string, unknown>)[k] === 'number') && typeof (m as Ignored).ran === 'boolean';
const read = (): Record<string, Ignored> => {
  const raw = local.get<unknown>(KEY, {}), now = Date.now(), out: Record<string, Ignored> = {};
  if (raw && typeof raw === 'object') for (const [id, m] of Object.entries(raw)) if (valid(m) && now - m.since < KEEP) out[id] = { ...m, ask: typeof m.ask === 'string' ? m.ask : null };
  return out;
};

/** Sessions swiped out of In progress on this device, each with what it was doing then. */
export const ignored = create<{ marks: Marks; ignore: (s: SlimSession, l: LiveRow | null) => void; restore: (id: string) => void; drop: (ids: string[]) => void }>(set => {
  const save = (marks: Record<string, Ignored>) => { local.set(KEY, marks); set({ marks }); };
  return {
    marks: read(),
    ignore: (s, l) => save({ ...read(), [s.id]: ignoreMark(s, l, Date.now()) }),
    restore: id => { const marks = read(); delete marks[id]; save(marks); },
    drop: ids => { const marks = read(); let changed = false; for (const id of ids) if (id in marks) { delete marks[id]; changed = true; } if (changed) save(marks); },
  };
});
