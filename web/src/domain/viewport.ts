const KEYBOARD = 120;   // a keyboard takes at least this much; toolbars and bars take less

/**
 * The part of the screen the app should fill. On an iPhone the keyboard lies over the page instead of making it
 * shorter, so the app follows the visible part while something is typed. An iPhone home-screen app is often told a
 * height without the status bar, which it fills anyway. A keyboard-short height with nothing focused (on opening or
 * coming back) is real: the phone draws nothing below it, so the app keeps the composer inside it (seen on a phone:
 * i590 with the composer placed at 752-912 and nothing drawn past 590).
 *
 * Where it goes is measured, not worked out from the reported offset: `origin` is where a box fixed at the top
 * actually lands, from the top of what is seen. iOS scrolls the page under fixed boxes by the keyboard's height
 * in one state (origin -427, offset 427) and reports an offset the page has already taken up in another (origin 0,
 * offset 68); only the measurement is right in both.
 */
export function viewportBox(v: { app: boolean; full: number; typing: boolean; height: number; origin: number }): { height: number; top: number; keys: boolean } {
  const keys = v.typing && v.full - v.height > KEYBOARD;
  // A status-bar-short or sliver height (69, 0: a passing glitch) is filled; a keyboard-short one is kept.
  const fill = v.app && !keys && (v.full - v.height <= KEYBOARD || v.height < v.full / 2);
  const height = Math.round(fill ? Math.max(v.full, v.height) : v.height);
  return { height, top: Math.max(0, Math.round(-v.origin)), keys };
}

/** Whether a keyboard may be up for the element that has the focus. */
export function typingIn(el: Element | null): boolean {
  if (!(el instanceof HTMLElement)) return false;
  if (el.isContentEditable) return true;
  if (el instanceof HTMLTextAreaElement) return !el.readOnly && !el.disabled;
  if (el instanceof HTMLInputElement) return !el.readOnly && !el.disabled && !['button', 'checkbox', 'radio', 'range', 'color', 'file', 'submit', 'reset', 'image', 'hidden'].includes(el.type);
  return el instanceof HTMLSelectElement;
}
