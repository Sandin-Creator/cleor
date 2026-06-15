/** @typedef {{ x: number, y: number }} Point */

const DEFAULT_PAD = 20;
const MIN_BBOX_W = 280;
const MIN_BBOX_H = 220;

const urlParams = typeof window !== 'undefined' ? new URLSearchParams(window.location.search) : null;
const paramConf = urlParams ? parseFloat(urlParams.get('min_conf')) : NaN;
export const MIN_FIXTURE_CONFIDENCE = !isNaN(paramConf) ? paramConf : 0.38;

/**
 * Expand label-sized bboxes so fixture markers have room to spread.
 * @param {number[]} bbox [x, y, w, h]
 */
export function ensureRoomBBox(bbox, minW = MIN_BBOX_W, minH = MIN_BBOX_H) {
  const [x, y, w, h] = bbox || [0, 0, 0, 0];
  if (w <= 0 || h <= 0) return [x, y, minW, minH];
  if (w >= minW && h >= minH) return [x, y, w, h];
  const cx = x + w / 2;
  const cy = y + h / 2;
  const nw = Math.max(w, minW);
  const nh = Math.max(h, minH);
  return [Math.round(cx - nw / 2), Math.round(cy - nh / 2), nw, nh];
}

/**
 * @param {number[]} bbox [x, y, w, h]
 * @param {Point[]|number[][]|null} polygon
 */
export function roomBounds(bbox, polygon) {
  const b = ensureRoomBBox(bbox);
  if (polygon?.length >= 3) {
    let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
    for (const p of polygon) {
      const px = Array.isArray(p) ? p[0] : p.x;
      const py = Array.isArray(p) ? p[1] : p.y;
      minX = Math.min(minX, px);
      minY = Math.min(minY, py);
      maxX = Math.max(maxX, px);
      maxY = Math.max(maxY, py);
    }
    return { x: minX, y: minY, width: maxX - minX, height: maxY - minY };
  }
  const [x, y, w, h] = b;
  return { x, y, width: w, height: h };
}

function pointInPolygon(x, y, polygon) {
  if (!polygon || polygon.length < 3) return true;
  let inside = false;
  for (let i = 0, j = polygon.length - 1; i < polygon.length; j = i++) {
    const pi = polygon[i];
    const pj = polygon[j];
    const xi = Array.isArray(pi) ? pi[0] : pi.x;
    const yi = Array.isArray(pi) ? pi[1] : pi.y;
    const xj = Array.isArray(pj) ? pj[0] : pj.x;
    const yj = Array.isArray(pj) ? pj[1] : pj.y;
    const intersect = yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi;
    if (intersect) inside = !inside;
  }
  return inside;
}

function hasFixtureCoordinates(f) {
  if (!['toilet', 'sink', 'urinal'].includes(f.type)) return false;
  return !((f.x ?? 0) === 0 && (f.y ?? 0) === 0);
}

function isUsableFixtureDetection(f) {
  if (!hasFixtureCoordinates(f)) return false;
  // Confidence 0 means unset in template pipeline — coordinates are still authoritative.
  if ((f.confidence ?? 0) > 0 && (f.confidence ?? 0) < MIN_FIXTURE_CONFIDENCE) return false;
  return true;
}

/**
 * @param {object} annotations
 * @param {string} roomId
 * @param {Point[]|number[][]|null} polygon
 */
export function fixturesForRoom(annotations, roomId, polygon) {
  const rid = (roomId || '').toUpperCase();
  const out = [];
  for (const f of annotations.fixtures || []) {
    if (f.location && f.location !== 'inside_bathroom') continue;
    const fRoom = (f.room_id || '').toUpperCase();
    const fArea = (f.area_id || '').toUpperCase();
    let inRoom = fRoom === rid || fArea === rid;
    if (!inRoom && polygon?.length >= 3 && hasFixtureCoordinates(f)) {
      inRoom = pointInPolygon(f.x, f.y, polygon);
    }
    if (!inRoom) continue;
    out.push(f);
  }
  return out;
}

/**
 * Place markers on detected fixture coordinates; grid layout only for missing/low-confidence slots.
 * @param {string} roomId
 * @param {object[]} roomFixtures
 * @param {{ toilet: number, sink: number, urinal: number }} counts
 * @param {number[]} bbox
 * @param {Point[]|number[][]|null} polygon
 */
export function generateMarkersForRoom(roomId, roomFixtures, counts, bbox, polygon) {
  const usable = roomFixtures.filter(isUsableFixtureDetection);

  if (usable.length > 0) {
    const typeIdx = { toilet: 0, sink: 0, urinal: 0 };
    const markers = [];
    for (const f of usable) {
      const i = typeIdx[f.type] ?? 0;
      typeIdx[f.type] = i + 1;
      markers.push({
        id: `det-${roomId}-${f.type}-${i}`,
        type: f.type,
        x: f.x,
        y: f.y,
        confidence: f.confidence,
        source: 'ai',
        room_id: roomId,
      });
    }

    const placed = countMarkersFromList(markers);
    const deficits = {
      toilet: Math.max(0, (counts.toilet || 0) - placed.toilet),
      sink: Math.max(0, (counts.sink || 0) - placed.sink),
      urinal: Math.max(0, (counts.urinal || 0) - placed.urinal),
    };
    const deficitTotal = deficits.toilet + deficits.sink + deficits.urinal;
    if (deficitTotal > 0) {
      markers.push(...generateMarkersFromCounts(roomId, deficits, bbox, polygon));
    }
    return markers;
  }

  const total = (counts.toilet || 0) + (counts.sink || 0) + (counts.urinal || 0);
  if (total > 0) return generateMarkersFromCounts(roomId, counts, bbox, polygon);
  return [];
}

function countMarkersFromList(markers) {
  const c = { toilet: 0, sink: 0, urinal: 0 };
  for (const m of markers) {
    if (c[m.type] !== undefined) c[m.type]++;
  }
  return c;
}

/**
 * @param {string} roomId
 * @param {{ toilet: number, sink: number, urinal: number }} counts
 * @param {number[]} bbox
 * @param {Point[]|number[][]|null} polygon
 */
export function generateMarkersFromCounts(roomId, counts, bbox, polygon) {
  const expanded = ensureRoomBBox(bbox);
  const b = roomBounds(expanded, polygon);
  if (b.width <= 0 || b.height <= 0) return [];

  const entries = [
    ['toilet', counts.toilet || 0],
    ['sink', counts.sink || 0],
    ['urinal', counts.urinal || 0],
  ];
  const total = entries.reduce((s, [, n]) => s + n, 0);
  if (total === 0) return [];

  const pad = DEFAULT_PAD;
  const cols = Math.max(1, Math.ceil(Math.sqrt(total)));
  const rows = Math.ceil(total / cols);
  const innerW = Math.max(1, b.width - pad * 2);
  const innerH = Math.max(1, b.height - pad * 2);
  const spacingX = cols > 1 ? innerW / (cols - 1) : 0;
  const spacingY = rows > 1 ? innerH / (rows - 1) : 0;

  const markers = [];
  let idx = 0;

  for (const [type, n] of entries) {
    for (let i = 0; i < n; i++) {
      const col = idx % cols;
      const row = Math.floor(idx / cols);
      let x = Math.round(b.x + pad + col * spacingX);
      let y = Math.round(b.y + pad + row * spacingY);

      if (polygon?.length >= 3 && !pointInPolygon(x, y, polygon)) {
        x = Math.round(b.x + b.width / 2 + (col - (cols - 1) / 2) * Math.min(48, spacingX || 48));
        y = Math.round(b.y + b.height / 2 + (row - (rows - 1) / 2) * Math.min(48, spacingY || 48));
      }

      x = clamp(x, b.x + pad, b.x + b.width - pad);
      y = clamp(y, b.y + pad, b.y + b.height - pad);

      markers.push({
        id: `gen-${roomId}-${type}-${i}`,
        type,
        x,
        y,
        source: 'ai',
        room_id: roomId,
      });
      idx++;
    }
  }
  return markers;
}

function clamp(v, lo, hi) {
  return Math.max(lo, Math.min(hi, v));
}

/**
 * @param {string} rid
 * @param {Record<string, Record<string, number>>} byRoom
 */
export function aiCountsForRoom(rid, byRoom) {
  const bc = byRoom[rid];
  if (!bc) return { toilet: 0, sink: 0, urinal: 0 };
  return {
    toilet: bc.toilet || 0,
    sink: bc.sink || 0,
    urinal: bc.urinal || 0,
  };
}

export function reviewStatusFromCounts(labelConf, counts) {
  const total = (counts.toilet || 0) + (counts.sink || 0) + (counts.urinal || 0);
  if (total === 0) return 'red';
  if (labelConf >= 0.75) return 'green';
  if (labelConf >= 0.5) return 'yellow';
  return 'red';
}

/** Default label pin position for a room. */
export function roomLabelPos(room) {
  if (room.label_x != null && room.label_y != null) {
    return { x: room.label_x, y: room.label_y };
  }
  const [x, y, w, h] = room.bbox || [0, 0, 0, 0];
  return { x: Math.round(x + w / 2), y: Math.round(y + h / 2) };
}

export function fixtureConfidenceFromMarkers(markers, labelConf) {
  if (!markers?.length) return 0.3;
  const scored = markers.filter((m) => (m.confidence ?? 0) > 0);
  if (scored.length) {
    return scored.reduce((s, m) => s + m.confidence, 0) / scored.length;
  }
  const detected = markers.filter((m) => m.id?.startsWith('det-'));
  if (detected.length === markers.length && detected.length > 0) return labelConf * 0.9;
  return labelConf * 0.85;
}

export { MIN_BBOX_W, MIN_BBOX_H, DEFAULT_PAD, MIN_FIXTURE_CONFIDENCE };
