/** Room import validation — mirrors internal/review/rooms.go */

const NUMBERED_ROOM_ID = /^10\d{2}$/;
const ALPHA_ROOM_ID = /^A\d{3}$/;
const LETTER_ROOM_ID = /^[NM]$/;
const NUMBERED_IN_LABEL = /(?:^|\b)(?:WC|KPH)[\s/\-]*(10\d{2})\b/i;
const ALPHA_IN_LABEL = /(?:^|\b)(?:WC)[\s/\-]*(A\d{3})\b/i;
const LETTER_IN_LABEL = /^WC[\s/\-]+([NM])$/i;

const GENERIC_BATHROOM_LABELS = new Set(['WC', 'KPH', 'KYLPYHUONE', 'PESUHUONE', 'WE']);

export function isKnownRoomCode(rid) {
  const id = (rid || '').trim().toUpperCase();
  if (!id || id === 'WC') return false;
  return NUMBERED_ROOM_ID.test(id) || ALPHA_ROOM_ID.test(id) || LETTER_ROOM_ID.test(id);
}

export function isUnidentifiedRoomId(rid) {
  return (rid || '').trim().toUpperCase().startsWith('WC-U');
}

export function isValidImportRoomId(rid) {
  return isKnownRoomCode(rid) || isUnidentifiedRoomId(rid);
}

export function isGenericBathroomLabel(label) {
  return GENERIC_BATHROOM_LABELS.has((label || '').trim().toUpperCase());
}

export function extractRoomIdFromLabel(label) {
  const text = (label || '').trim();
  const upper = text.toUpperCase();
  let m = NUMBERED_IN_LABEL.exec(text);
  if (m?.[1]) return m[1].toUpperCase();
  m = ALPHA_IN_LABEL.exec(text);
  if (m?.[1]) return m[1].toUpperCase();
  m = LETTER_IN_LABEL.exec(upper);
  if (m?.[1]) return m[1].toUpperCase();
  return '';
}

export function resolveImportRoomId(h) {
  const rid = (h.room_id || '').trim().toUpperCase();
  if (isValidImportRoomId(rid)) return rid;
  return extractRoomIdFromLabel(h.label);
}

function isValidImportBBox(bbox) {
  const w = bbox?.[2] ?? 0;
  const h = bbox?.[3] ?? 0;
  return w > 0 && h > 0;
}

function highlightCenter(h) {
  if (!isValidImportBBox(h.bbox)) return { x: 0, y: 0 };
  return { x: h.bbox[0] + h.bbox[2] / 2, y: h.bbox[1] + h.bbox[3] / 2 };
}

export function shouldSkipBathroomLabel(h, rid, geom, markerFixtures) {
  if (isKnownRoomCode(rid)) return { skip: false, reason: '' };

  const label = (h.label || '').trim() || 'WC';
  let hasFixtures = hasFixtureClusterBoundary(markerFixtures);
  let hasBoundary = hasValidRoomBoundary(geom) || hasFixtures;

  if (isUnidentifiedRoomId(rid)) {
    hasBoundary = hasFixtures;
  }

  if (hasFixtures && hasBoundary) return { skip: false, reason: '' };

  const reasons = [];
  if (isGenericBathroomLabel(label) || isUnidentifiedRoomId(rid) || !(h.room_id || '').trim() || (h.room_id || '').trim().toUpperCase() === 'WC') {
    reasons.push('missing room id');
  }
  if (!hasBoundary) reasons.push('invalid bbox');
  if (!hasFixtures) reasons.push('no fixtures');
  if (!reasons.length) return { skip: false, reason: '' };
  return { skip: true, reason: reasons.join(' / ') };
}

function hasFixtureClusterBoundary(fixtures) {
  return (fixtures || []).some((f) => {
    const conf = f.confidence ?? 0;
    return (f.x ?? 0) !== 0 || (f.y ?? 0) !== 0;
  });
}

function hasValidRoomBoundary(geom) {
  if (!geom) return false;
  if (geom.polygon?.length >= 3) return true;
  const [,, w, h] = geom.bbox || [];
  return geom.fromSegment && w >= 120 && h >= 120;
}

export function nextUnidentifiedRoomId(seen) {
  for (let n = 1; ; n++) {
    const rid = `WC-U${n}`;
    if (!seen.has(rid)) return rid;
  }
}

export function isDuplicateUnpairedLabel(h, rid, accepted) {
  if (isKnownRoomCode(rid)) return false;
  const { x: hcx, y: hcy } = highlightCenter(h);
  if (!hcx && !hcy) return false;
  for (const a of accepted) {
    if (!isKnownRoomCode(a.room_id)) continue;
    const dx = hcx - a.x;
    const dy = hcy - a.y;
    if (Math.hypot(dx, dy) < 280) return true;
  }
  return false;
}

export function logSkippedBathroomLabel(label, reason) {
  console.warn(`[review-import] Skipping unpaired bathroom label: ${label}, reason: ${reason}`);
}
