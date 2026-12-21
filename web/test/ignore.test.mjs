import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import test from 'node:test';

const source = stripTypeScriptTypes(readFileSync(new URL('../src/domain/ignore-rule.ts', import.meta.url), 'utf8'));
const { ignoreMark, stillIgnored } = await import(`data:text/javascript,${encodeURIComponent(source)}`);

const session = over => ({ id: 's', at: 1000, turns: 3, running: false, awaiting: false, ...over });
const approval = toolId => ({ phase: 'approval', approval: { toolId, tool: 'Bash', text: 'ls' }, question: null });

test('ignored while it waits for a reply: stays away while it keeps waiting', () => {
  const s = session({ awaiting: true }), m = ignoreMark(s, null, 0);
  assert.equal(stillIgnored(m, s, null), true);
});

test('ignored while it waits: comes back once a new message starts it', () => {
  const m = ignoreMark(session({ awaiting: true }), null, 0);
  assert.equal(stillIgnored(m, session({ running: true, at: 2000 }), null), false);
});

test('ignored while it waits: comes back when a later turn waits on you again', () => {
  const m = ignoreMark(session({ awaiting: true }), null, 0);
  assert.equal(stillIgnored(m, session({ awaiting: true, at: 3000, turns: 4 }), null), false);
});

test('ignored mid-run: stays away for the rest of that run, however much it does', () => {
  const m = ignoreMark(session({ running: true }), null, 0);
  assert.equal(stillIgnored(m, session({ running: true, at: 5000 }), null), true);
});

test('ignored mid-run: comes back when that run ends waiting on you', () => {
  const m = ignoreMark(session({ running: true }), null, 0);
  assert.equal(stillIgnored(m, session({ awaiting: true, at: 6000, turns: 4 }), null), false);
});

test('ignored on a permission request: the same request keeps it away, a new one brings it back', () => {
  const s = session({ running: true }), m = ignoreMark(s, approval('t1'), 0);
  assert.equal(stillIgnored(m, s, approval('t1')), true);
  assert.equal(stillIgnored(m, session({ running: true, at: 1500 }), null), true);
  assert.equal(stillIgnored(m, session({ running: true, at: 1500 }), approval('t2')), false);
});

test('ignored and then quiet: nothing brings it back until it moves', () => {
  const m = ignoreMark(session({ awaiting: true }), null, 0);
  assert.equal(stillIgnored(m, session({ at: 2000 }), null), true);
});
