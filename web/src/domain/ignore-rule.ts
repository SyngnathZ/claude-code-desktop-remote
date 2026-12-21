import type { LiveRow, SlimSession } from '../api/types';

/** What a session was doing when it was ignored. It stays out of In progress until it does something after that. */
export type Ignored = { at: number; turns: number; ran: boolean; ask: string | null; since: number };

/** The request a session waits on, so a new one can be told from the one that was ignored. */
export const askKey = (l: LiveRow | null | undefined): string | null =>
  l?.approval ? `a:${l.approval.toolId}` : l?.question ? `q:${l.question.id}` : l?.offer ? `o:${l.offer.taskId}` : l?.dialog ? `d:${l.dialog.id}` : null;

export const ignoreMark = (s: SlimSession, l: LiveRow | null | undefined, now: number): Ignored =>
  ({ at: s.at, turns: s.turns ?? 0, ran: s.running, ask: askKey(l), since: now });

/**
 * Whether an ignored session still stays out of In progress. It comes back with anything new: a request other than the
 * one it waited on, or, while it works or waits, a turn after the ignored one. A session ignored mid-run stays away
 * for the rest of that run (it may be stuck); one ignored while it waited comes back as soon as it moves again.
 */
export function stillIgnored(m: Ignored, s: SlimSession, l: LiveRow | null | undefined): boolean {
  const ask = askKey(l);
  if (ask && ask !== m.ask) return false;
  if (!s.running && !ask && !s.awaiting) return true;   // quiet: nothing to keep out of the way, nothing new yet
  const turns = s.turns ?? 0;
  return m.ran ? turns <= m.turns : s.at <= m.at && turns <= m.turns;
}
