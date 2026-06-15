import { formatFiDate, fixtureLabel } from './i18n.js';

/** @typedef {{ at: string, user: string, action: string, detail: string }} HistoryEntry */

const VISIBLE_ACTIONS = new Set([
  'approved',
  'approved_again',
  'reopened',
  'rejected',
  'added',
  'deleted',
  'counts_changed',
]);

/** @param {import('./store.js').Room} room */
export function ensureHistory(room) {
  if (!room.history) room.history = [];
}

/** @param {import('./store.js').Room} room */
export function logRoomEvent(room, user, action, detail) {
  ensureHistory(room);
  room.history.push({
    at: new Date().toISOString(),
    user: user || 'Tarkistaja',
    action,
    detail,
  });
}

/** @param {HistoryEntry} entry */
export function isVisibleHistoryEntry(entry) {
  return VISIBLE_ACTIONS.has(entry.action);
}

/** @param {import('./store.js').Room} room */
export function visibleHistoryEntries(room) {
  return (room.history || []).filter(isVisibleHistoryEntry);
}

/** @param {HistoryEntry} entry */
export function historyEntryMeta(entry) {
  switch (entry.action) {
    case 'approved':
    case 'approved_again':
      return { className: 'history-approved', badge: '✓ Hyväksytty', icon: '✓' };
    case 'reopened':
      return { className: 'history-reopened', badge: '↺ Avattu uudelleen', icon: '↺' };
    case 'rejected':
      return { className: 'history-rejected', badge: '✕ Hylätty', icon: '✕' };
    case 'added':
      return { className: 'history-added', badge: '+ Lisätty', icon: '+' };
    case 'deleted':
      return { className: 'history-deleted', badge: '✕ Poistettu', icon: '✕' };
    case 'counts_changed':
      return { className: 'history-counts', badge: '≠ Määrät', icon: '≠' };
    default:
      return { className: '', badge: '', icon: '' };
  }
}

/** @param {HistoryEntry} entry */
export function formatHistoryLine(entry) {
  const when = formatFiDate(entry.at);
  const who = entry.user;
  switch (entry.action) {
    case 'approved':
      return `${when}\n${who} hyväksyi huoneen.`;
    case 'approved_again':
      return `${when}\n${who} hyväksyi huoneen uudelleen.`;
    case 'reopened':
      return `${when}\n${who} avasi huoneen uudelleen muokkausta varten.`;
    case 'rejected':
      return `${when}\n${who} hylkäsi huoneen.${entry.detail ? ` ${entry.detail}` : ''}`;
    case 'added':
      return `${when}\n${who} lisäsi huoneen.`;
    case 'deleted':
      return `${when}\n${who} poisti huoneen.`;
    case 'counts_changed':
      return `${when}\n${who} ${entry.detail}.`;
    default:
      return `${when}\n${who}: ${entry.detail}`;
  }
}

/** @param {import('./store.js').Counts} before */
/** @param {import('./store.js').Counts} after */
export function countChangeDetail(before, after) {
  const parts = [];
  for (const [key, label] of Object.entries(fixtureLabel)) {
    const b = before[key] ?? 0;
    const a = after[key] ?? 0;
    if (b !== a) parts.push(`muutti ${label}-määrän: ${b} → ${a}`);
  }
  return parts.join('; ') || '';
}
