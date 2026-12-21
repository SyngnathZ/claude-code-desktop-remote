import { useEffect, useRef, useState, type RefObject } from 'react';

const WIDE = 148;   // two buttons
const FLING = 96;   // how far a row is pulled to the right before letting go ignores it
/** Pulling a row to the left uncovers its buttons, one row at a time. Pulling one marked `data-ignore` to the right and letting go ignores it. */
export function useSwipe(list: RefObject<HTMLElement | null>, on: boolean, onIgnore?: (id: string) => void): [string | null, () => void] {
  const [id, setId] = useState<string | null>(null), close = () => { list.current?.querySelectorAll<HTMLElement>('.rw').forEach(r => { r.style.transform = ''; }); setId(null); };
  const ignore = useRef(onIgnore); ignore.current = onIgnore;
  useEffect(() => {
    const el = list.current; if (!el || !on) return;
    let g: { row: HTMLElement; id: string; x: number; y: number; base: number; d: number; on: boolean; left: boolean; right: boolean; dir: number } | null = null, open: HTMLElement | null = null, swallow = false, hide: ReturnType<typeof setTimeout> | undefined;
    const shut = () => { if (!open) return; open.style.transform = ''; open = null; setTimeout(() => { if (!open && !g?.on) setId(null); }, 260); };
    const start = (e: TouchEvent) => {
      const t = e.target as HTMLElement, row = t.closest<HTMLElement>('[data-swipe] .rw'); swallow = false;
      if (t.closest('.swa')) return;
      if (open && open !== row) { shut(); swallow = true; return; }   // the first tap elsewhere only puts it away
      const li = row?.closest<HTMLElement>('[data-swipe]');
      g = row && li && e.touches.length === 1 ? { row, id: li.dataset.swipe!, x: e.touches[0]!.clientX, y: e.touches[0]!.clientY, base: open === row ? -WIDE : 0, d: 0, on: false,
        left: !('noleft' in li.dataset), right: 'ignore' in li.dataset && open !== row, dir: 0 } : null;
      if (row && open === row) swallow = true;   // a tap on the open row puts it away (a row that cannot be pulled is never open)
    };
    const move = (e: TouchEvent) => {
      if (!g) return;
      const dx = e.touches[0]!.clientX - g.x, dy = e.touches[0]!.clientY - g.y;
      if (!g.on) {
        if (Math.abs(dy) > 10) { g = null; return; }
        if (Math.abs(dx) < 10) return;
        g.dir = dx > 0 && !g.base ? 1 : -1;
        if (g.dir > 0 ? !g.right : !g.left && !g.base) { if (g.dir < 0) g = null; return; }
        g.on = true; swallow = true; g.row.classList.add('drag'); if (g.dir < 0) setId(g.id);
        else { const li = g.row.parentElement!, under = li.querySelector<HTMLElement>('.swi'); clearTimeout(hide); li.classList.add('pulling'); if (under) under.style.height = `${g.row.offsetHeight}px`; }
      }
      if (g.dir > 0) { const to = Math.max(0, dx); g.d = to; g.row.style.transform = `translateX(${Math.round(to > FLING * 1.5 ? FLING * 1.5 + (to - FLING * 1.5) / 3 : to)}px)`; g.row.parentElement!.classList.toggle('far', to > FLING); return; }
      const to = Math.min(0, g.base + dx); g.d = to; g.row.style.transform = `translateX(${Math.round(to < -WIDE ? -WIDE + (to + WIDE) / 4 : to)}px)`;
    };
    const end = (e: TouchEvent) => {
      const was = g; g = null; if (!was) return;
      was.row.classList.remove('drag'); if (!was.on) { if (open === was.row) shut(); return; }
      if (was.dir > 0) {
        const li = was.row.parentElement!; was.row.style.transform = ''; li.classList.remove('far');
        hide = setTimeout(() => li.classList.remove('pulling'), 400);   // once the row has slid back over it
        if (was.d > FLING && e.type === 'touchend') ignore.current?.(was.id);   // not when the system takes the touch away
        return;
      }
      open = was.row; if (was.d < (was.base ? -WIDE * 0.75 : -WIDE * 0.4)) was.row.style.transform = `translateX(${-WIDE}px)`; else shut();
    };
    const click = (e: MouseEvent) => { if (swallow && !(e.target as HTMLElement).closest('.swa')) { e.preventDefault(); e.stopPropagation(); } swallow = false; };
    const scroll = () => { if (open) shut(); };
    el.addEventListener('touchstart', start, { passive: true }); el.addEventListener('touchmove', move, { passive: true }); el.addEventListener('touchend', end); el.addEventListener('touchcancel', end); el.addEventListener('click', click, true); el.addEventListener('scroll', scroll, { passive: true });
    return () => { clearTimeout(hide); el.removeEventListener('touchstart', start); el.removeEventListener('touchmove', move); el.removeEventListener('touchend', end); el.removeEventListener('touchcancel', end); el.removeEventListener('click', click, true); el.removeEventListener('scroll', scroll); };
  }, [list, on]);
  return [id, close];
}
