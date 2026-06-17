/** @typedef {{ id: string, type: string, x: number, y: number, confidence?: number, source: string, room_id: string }} Marker */
/** @typedef {{ toilet: number, sink: number, urinal: number }} Counts */
/** @typedef {{ approved: boolean, approved_by?: string, approved_at?: string, notes?: string }} Approval */
/** @typedef {{ at: string, user: string, action: string, detail: string }} HistoryEntry */
/** @typedef {{ room_id: string, label: string, room_type: string, area_sqm?: string, detection_source: string, review_status: string, bbox: number[], polygon?: number[][], label_x?: number, label_y?: number, approval: Approval, approval_modified?: boolean, reopened?: boolean, history?: HistoryEntry[], ai_counts: Counts, final_counts: Counts, confidence: Record<string, number>, ai_explanation?: string, markers: Marker[], sales_suggestions?: object[] }} Room */
/** @typedef {{ meta: object, ai_snapshot: object, rooms: Room[] }} Project */

import {
  aiCountsForRoom,
  ensureRoomBBox,
  fixtureConfidenceFromMarkers,
  fixturesForRoom,
  generateMarkersForRoom,
  reviewStatusFromCounts,
  roomLabelPos,
  MIN_BBOX_W,
  MIN_BBOX_H,
} from './markers.js';
import {
  isDuplicateUnpairedLabel,
  isKnownRoomCode,
  isValidImportRoomId,
  logSkippedBathroomLabel,
  nextUnidentifiedRoomId,
  resolveImportRoomId,
  shouldSkipBathroomLabel,
} from './rooms.js';

const FIXTURE_TYPES = ['toilet', 'sink', 'urinal'];

export const ROOM_TYPES = ['WC', 'WC/N', 'WC/M', 'KPH', 'KYLPYHUONE', 'PESUHUONE', 'Other'];

export function countMarkers(markers) {
  const c = { toilet: 0, sink: 0, urinal: 0 };
  for (const m of markers || []) {
    if (c[m.type] !== undefined) c[m.type]++;
  }
  return c;
}

export function reviewStatusDotClass(status) {
  if (status === 'green') return 'green';
  if (status === 'red') return 'red';
  return 'yellow';
}

export function pct(n) {
  return `${Math.round(n * 100)}%`;
}

export function importFromAnnotations(annotations, projectName, blueprintName) {
  const rooms = [];
  const seen = new Set();
  const accepted = [];
  const byRoom = annotations.by_room || {};

  for (const h of annotations.bathroom_labels || []) {
    const resolvedRid = resolveImportRoomId(h);
    const polygon = h.polygon || null;
    const geom = { bbox: h.bbox, polygon, fromSegment: false };

    const countKey = (h.room_id || '').toUpperCase() || resolvedRid;
    let aiCounts = aiCountsForRoom(countKey, byRoom);
    if (aiCounts.toilet + aiCounts.sink + aiCounts.urinal === 0 && resolvedRid) {
      aiCounts = aiCountsForRoom(resolvedRid, byRoom);
    }
    const bbox = ensureRoomBBox(h.bbox);
    const roomFixtures = fixturesForRoom(annotations, resolvedRid, polygon);
    const label = (h.label || '').trim() || 'WC';
    const { skip, reason } = shouldSkipBathroomLabel(h, resolvedRid, geom, roomFixtures);
    if (skip) {
      logSkippedBathroomLabel(label, reason);
      continue;
    }
    if (isDuplicateUnpairedLabel(h, resolvedRid, accepted)) {
      logSkippedBathroomLabel(label, 'duplicate area near valid room');
      continue;
    }

    let rid = resolvedRid;
    let displayLabel = h.label || `WC ${rid}`;
    if (!isValidImportRoomId(rid)) {
      rid = nextUnidentifiedRoomId(seen);
      displayLabel = 'WC ilman tunnusta';
    }
    if (!rid || seen.has(rid)) {
      if (rid) logSkippedBathroomLabel(label, 'duplicate room id');
      continue;
    }
    seen.add(rid);

    const markers = generateMarkersForRoom(resolvedRid, roomFixtures, aiCounts, bbox, polygon);

    const labelPos = roomLabelPos({ bbox, label_x: h.label_x, label_y: h.label_y });

    const labelConf = h.confidence ?? 0.7;
    let reviewStatus = (h.source === 'stall_inferred' || h.source === 'label_only' || !isKnownRoomCode(resolvedRid))
      ? 'yellow'
      : reviewStatusFromCounts(labelConf, aiCounts);
    const fixtureConf = fixtureConfidenceFromMarkers(markers, labelConf);

    rooms.push({
      room_id: rid,
      label: displayLabel,
      room_type: h.room_type || 'WC',
      area_sqm: '',
      detection_source: formatSource(annotations.fixture_source),
      review_status: reviewStatus,
      bbox,
      polygon: polygon || undefined,
      label_x: labelPos.x,
      label_y: labelPos.y,
      approval: { approved: false },
      ai_counts: { ...aiCounts },
      final_counts: countMarkers(markers),
      confidence: {
        room: labelConf,
        boundary: labelConf * 0.97,
        fixtures: fixtureConf,
        ocr: labelConf,
        overall: (labelConf * 2 + fixtureConf + labelConf * 0.97) / 4,
      },
      ai_explanation: buildMarkerExplanation(rid, aiCounts, markers, annotations),
      markers,
      sales_suggestions: [],
      history: [],
    });
    accepted.push({ room_id: rid, x: labelPos.x, y: labelPos.y });
  }

  return {
    meta: {
      name: projectName,
      uploaded_at: new Date().toISOString(),
      status: 'review_required',
      blueprint_path: blueprintName,
      source_annotations: 'annotations.json',
    },
    ai_snapshot: annotations,
    rooms,
  };
}

function buildMarkerExplanation(rid, counts, markers, annotations) {
  const detected = markers.filter((m) => m.id?.startsWith('det-')).length;
  const generated = markers.filter((m) => m.id?.startsWith('gen-')).length;
  const parts = [
    `Room ${rid}: counted ${counts.toilet} toilet(s), ${counts.sink} sink(s), ${counts.urinal} urinal(s).`,
  ];
  if (detected > 0) parts.push(`${detected} marker(s) placed on detected fixture positions.`);
  if (generated > 0) {
    parts.push(`${generated} marker(s) placed with estimated layout (position unknown or low confidence).`);
  }
  if (detected === 0 && generated === 0) parts.push('No fixture markers — add during review.');
  for (const n of annotations.fixture_audit || []) {
    if ((n.room_id || '').toUpperCase() === rid && n.action === 'dropped') {
      parts.push(`Note: ${n.reason || 'low confidence'}.`);
    }
  }
  return parts.join(' ');
}

function formatSource(src) {
  if (!src || src === 'template') return 'Room detection + fixture counting';
  if (src.includes('only')) return 'Room detection + vision counting';
  return src;
}

export function projectProgress(project) {
  const total = project.rooms.length;
  const approved = project.rooms.filter((r) => r.approval.approved).length;
  const rejected = project.rooms.filter((r) => isRoomRejected(r)).length;
  const reviewed = approved + rejected;
  return {
    total,
    approved,
    rejected,
    reviewed,
    remaining: total - reviewed,
    percent: total ? Math.round((reviewed / total) * 100) : 0,
  };
}

export function isRoomReviewed(room) {
  return isRoomLocked(room) || isRoomRejected(room);
}

export function isProjectReviewComplete(project) {
  const p = projectProgress(project);
  return p.total > 0 && p.reviewed === p.total;
}

export function allRoomsApproved(project) {
  const p = projectProgress(project);
  return p.total > 0 && p.approved === p.total;
}

/** @typedef {{ exported?: boolean, exported_at?: string, dataset_version?: string, training_prompt_shown?: boolean }} TrainingExportMeta */

export function ensureTrainingMeta(project) {
  if (!project.meta) project.meta = {};
  if (!project.meta.training_export) {
    project.meta.training_export = {
      exported: false,
      training_prompt_shown: false,
    };
  }
  return project.meta.training_export;
}

export function markTrainingExported(project, { version, exportedAt } = {}) {
  const te = ensureTrainingMeta(project);
  te.exported = true;
  te.exported_at = exportedAt || new Date().toISOString();
  te.dataset_version = version || te.dataset_version || 'v1';
  te.training_prompt_shown = true;
}

export function markTrainingPromptShown(project) {
  ensureTrainingMeta(project).training_prompt_shown = true;
}

export function trainingExportStatusText(project) {
  ensureTrainingMeta(project);
  const te = project.meta.training_export;
  if (!te.exported) return 'Ei viety';
  const version = te.dataset_version || 'v1';
  if (te.exported_at) {
    const d = new Date(te.exported_at);
    const date = d.toLocaleString('fi-FI', {
      day: 'numeric', month: 'numeric', year: 'numeric',
      hour: '2-digit', minute: '2-digit',
    });
    return `Viety dataset ${version} (${date})`;
  }
  return `Viety dataset ${version}`;
}

/** @param {import('./store.js').Project} project */
export function approvedRooms(project) {
  return project.rooms.filter((r) => isRoomLocked(r));
}

/** Sum fixture totals from room final_counts (not AI). */
export function projectFixtureTotals(project, { approvedOnly = false } = {}) {
  const rooms = approvedOnly ? approvedRooms(project) : project.rooms;
  const totals = { toilet: 0, sink: 0, urinal: 0 };
  for (const room of rooms) {
    const c = room.final_counts || {};
    totals.toilet += c.toilet ?? 0;
    totals.sink += c.sink ?? 0;
    totals.urinal += c.urinal ?? 0;
  }
  return totals;
}

/** @param {import('./store.js').Project} project */
export function projectReviewers(project) {
  const names = new Set();
  for (const room of approvedRooms(project)) {
    if (room.approval?.approved_by) names.add(room.approval.approved_by);
  }
  return [...names];
}

/** @param {import('./store.js').Project} project */
export function projectApprovedDate(project) {
  let latest = null;
  for (const room of approvedRooms(project)) {
    const at = room.approval?.approved_at;
    if (at && (!latest || at > latest)) latest = at;
  }
  return latest || new Date().toISOString();
}

/** @param {import('./store.js').Project} project */
export function aggregateSalesSuggestions(project, { approvedOnly = true } = {}) {
  const rooms = approvedOnly ? approvedRooms(project) : project.rooms;
  const map = new Map();
  for (const room of rooms) {
    for (const item of room.sales_suggestions || []) {
      if (!item?.type) continue;
      const prev = map.get(item.type) || { type: item.type, count: 0 };
      prev.count += item.count ?? 0;
      map.set(item.type, prev);
    }
  }
  return [...map.values()].sort((a, b) => a.type.localeCompare(b.type, 'fi'));
}

/** Aggregate sales suggestion counts and estimated value for dashboard. */
export function projectSalesStats(project) {
  let count = 0;
  let valueEur = 0;
  for (const room of project.rooms) {
    for (const item of room.sales_suggestions || []) {
      const n = item.count ?? 0;
      count += n;
      valueEur += (item.value_eur ?? 0) * n;
    }
  }
  return { count, valueEur: Math.round(valueEur) };
}

export function syncProjectStatus(project) {
  project.meta.status = isProjectReviewComplete(project) ? 'approved' : 'review_required';
}

export function updateRoomCounts(room) {
  room.final_counts = countMarkers(room.markers);
}

export function isRoomLocked(room) {
  return !!room?.approval?.approved;
}

export function isRoomRejected(room) {
  return !!room?.approval?.rejected;
}

/** User-facing shape color on blueprint — approval overrides AI confidence. */
export function roomShapeStatus(room) {
  if (!room) return 'yellow';
  if (isRoomLocked(room)) return 'approved';
  if (room.reopened) return 'reopened';
  return room.review_status || 'yellow';
}

/** Room list dot + checkmark — approval overrides AI confidence. */
export function roomListStatus(room) {
  if (isRoomLocked(room)) {
    return { dotClass: 'approved', showCheck: true };
  }
  if (isRoomRejected(room)) {
    return { dotClass: 'red', showCheck: true };
  }
  if (room.reopened) {
    return { dotClass: 'reopened', showCheck: false };
  }
  return { dotClass: room.review_status || 'yellow', showCheck: false };
}

export function aiStatusLabel(status) {
  if (status === 'green') return 'Korkea varmuus';
  if (status === 'red') return 'Ongelma tunnistuksessa';
  return 'Tarkistus suositeltu';
}

/** @param {import('./store.js').Room} room */
export function reopenRoom(room) {
  room.approval = { approved: false, rejected: false };
  room.approval_modified = true;
  room.reopened = true;
}

/** @param {import('./store.js').Room} room */
export function rejectRoom(room, reason = 'false_bathroom') {
  room.approval = { approved: false, rejected: true, reject_reason: reason };
  room.approval_modified = false;
  room.reopened = false;
  room.review_status = 'red';
}

/** @param {import('./store.js').Room} room */
export function hasEditablePolygon(room) {
  return room.polygon?.length >= 3;
}

/** @param {number[]} bbox */
export function bboxToPolygon(bbox) {
  const [x, y, w, h] = bbox;
  return [
    [x, y],
    [x + w, y],
    [x + w, y + h],
    [x, y + h],
  ];
}

/** @param {import('./store.js').Room} room */
export function convertRoomToPolygon(room) {
  room.polygon = bboxToPolygon(room.bbox);
}

/** @param {number[][]} polygon */
export function syncBBoxFromPolygon(polygon) {
  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
  for (const p of polygon) {
    minX = Math.min(minX, p[0]);
    minY = Math.min(minY, p[1]);
    maxX = Math.max(maxX, p[0]);
    maxY = Math.max(maxY, p[1]);
  }
  return [Math.round(minX), Math.round(minY), Math.round(maxX - minX), Math.round(maxY - minY)];
}

/** @param {import('./store.js').Room} room */
/** @param {number[][]} polygon */
export function setRoomPolygon(room, polygon) {
  room.polygon = polygon.map((p) => [Math.round(p[0]), Math.round(p[1])]);
  room.bbox = syncBBoxFromPolygon(room.polygon);
}

/** @param {import('./store.js').Room} room */
/** @param {number} x */
/** @param {number} y */
export function insertPolygonVertex(room, x, y) {
  const pts = (room.polygon || []).map((p) => [p[0] ?? p.x, p[1] ?? p.y]);
  if (pts.length < 3) return;
  let bestI = 0;
  let bestDist = Infinity;
  for (let i = 0; i < pts.length; i++) {
    const j = (i + 1) % pts.length;
    const d = distToSegment(x, y, pts[i][0], pts[i][1], pts[j][0], pts[j][1]);
    if (d < bestDist) {
      bestDist = d;
      bestI = i;
    }
  }
  pts.splice(bestI + 1, 0, [Math.round(x), Math.round(y)]);
  setRoomPolygon(room, pts);
}

/** @param {import('./store.js').Room} room */
/** @param {number} index */
export function removePolygonVertex(room, index) {
  const pts = (room.polygon || []).map((p) => [p[0] ?? p.x, p[1] ?? p.y]);
  if (pts.length <= 3 || index < 0 || index >= pts.length) return false;
  pts.splice(index, 1);
  setRoomPolygon(room, pts);
  return true;
}

function distToSegment(px, py, x1, y1, x2, y2) {
  const dx = x2 - x1;
  const dy = y2 - y1;
  if (dx === 0 && dy === 0) return Math.hypot(px - x1, py - y1);
  const t = Math.max(0, Math.min(1, ((px - x1) * dx + (py - y1) * dy) / (dx * dx + dy * dy)));
  return Math.hypot(px - (x1 + t * dx), py - (y1 + t * dy));
}

/** @param {import('./store.js').Room} room */
export function markRoomModified(room) {
  room.approval_modified = true;
  if (room.approval.approved) {
    room.approval.approved = false;
    room.approval.approved_at = undefined;
    room.approval.approved_by = undefined;
  }
}

/** @param {import('./store.js').Project} project */
export function uniqueRoomId(project, base = 'WC') {
  const ids = new Set(project.rooms.map((r) => r.room_id.toUpperCase()));
  let id = base.toUpperCase();
  if (!ids.has(id)) return id;
  for (let i = 2; i < 1000; i++) {
    const candidate = `${base.toUpperCase()}-${i}`;
    if (!ids.has(candidate)) return candidate;
  }
  return `${base.toUpperCase()}-${Date.now()}`;
}

/** @param {import('./store.js').Project} project */
/** @param {number} x */
/** @param {number} y */
export function createRoomAt(project, x, y) {
  const roomId = uniqueRoomId(project, 'WC');
  const bbox = [
    Math.round(x - MIN_BBOX_W / 2),
    Math.round(y - MIN_BBOX_H / 2),
    MIN_BBOX_W,
    MIN_BBOX_H,
  ];
  const room = {
    room_id: roomId,
    label: 'WC',
    room_type: 'WC',
    area_sqm: '',
    detection_source: 'User added',
    review_status: 'yellow',
    bbox,
    label_x: Math.round(x),
    label_y: Math.round(y),
    approval: { approved: false },
    approval_modified: true,
    ai_counts: { toilet: 0, sink: 0, urinal: 0 },
    final_counts: { toilet: 0, sink: 0, urinal: 0 },
    confidence: { room: 0.5, boundary: 0.5, fixtures: 0.3, ocr: 0.5, overall: 0.45 },
    ai_explanation: 'User-added bathroom room. Add fixture markers and approve when ready.',
    markers: [],
    sales_suggestions: [],
    history: [],
  };
  project.rooms.push(room);
  return room;
}

/** @param {import('./store.js').Project} project */
/** @param {string} roomId */
export function deleteRoom(project, roomId) {
  const idx = project.rooms.findIndex((r) => r.room_id === roomId);
  if (idx < 0) return null;
  const [removed] = project.rooms.splice(idx, 1);
  return removed;
}

/** @param {import('./store.js').Project} project */
/** @param {import('./store.js').Room} room */
/** @param {string} newId */
export function renameRoomId(project, room, newId) {
  const id = newId.trim().toUpperCase();
  if (!id) return false;
  if (project.rooms.some((r) => r !== room && r.room_id.toUpperCase() === id)) return false;
  const oldId = room.room_id;
  room.room_id = id;
  room.label = room.label.replace(oldId, id);
  if (room.label === oldId || room.label === `WC ${oldId}`) {
    room.label = id.startsWith('WC') ? id : `WC ${id}`;
  }
  for (const m of room.markers) m.room_id = id;
  return true;
}

/** @param {import('./store.js').Room} room */
/** @param {number} dx */
/** @param {number} dy */
export function translateRoom(room, dx, dy) {
  const [x, y, w, h] = room.bbox;
  room.bbox = [x + dx, y + dy, w, h];
  if (room.label_x != null) room.label_x += dx;
  if (room.label_y != null) room.label_y += dy;
  if (room.polygon?.length) {
    room.polygon = room.polygon.map((p) => {
      const px = Array.isArray(p) ? p[0] : p.x;
      const py = Array.isArray(p) ? p[1] : p.y;
      return [px + dx, py + dy];
    });
  }
  for (const m of room.markers) {
    m.x += dx;
    m.y += dy;
  }
}

/** @param {import('./store.js').Room} room */
/** @param {number} labelX */
/** @param {number} labelY */
export function moveRoomLabel(room, labelX, labelY) {
  const old = roomLabelPos(room);
  const dx = labelX - old.x;
  const dy = labelY - old.y;
  translateRoom(room, dx, dy);
  room.label_x = labelX;
  room.label_y = labelY;
}

/** @param {import('./store.js').Room} room */
/** @param {number[]} bbox [x,y,w,h] */
export function setRoomBBox(room, bbox) {
  room.bbox = bbox.map(Math.round);
  if (room.polygon) delete room.polygon;
}

/** @param {import('./store.js').Room} room */
export function syncRoomLabel(room) {
  const pos = roomLabelPos(room);
  room.label_x = pos.x;
  room.label_y = pos.y;
}

export function regenerateMarkers(room) {
  room.markers = generateMarkersFromCounts(
    room.room_id,
    room.ai_counts,
    room.bbox,
    room.polygon || null,
  );
  updateRoomCounts(room);
}

export class History {
  constructor() {
    this.stack = [];
    this.future = [];
    this.max = 50;
  }

  push(project) {
    this.stack.push(structuredClone(project));
    if (this.stack.length > this.max) this.stack.shift();
    this.future = [];
  }

  undo(current) {
    if (!this.stack.length) return null;
    this.future.push(structuredClone(current));
    return this.stack.pop();
  }

  redo(current) {
    if (!this.future.length) return null;
    this.stack.push(structuredClone(current));
    return this.future.pop();
  }

  get canUndo() {
    return this.stack.length > 0;
  }

  get canRedo() {
    return this.future.length > 0;
  }
}

export function newMarkerId() {
  return `user-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
}

/** @param {import('./store.js').Room} room */
export function getRoomBounds(room, markerPad = 24) {
  if (room.polygon?.length >= 3) {
    const pts = normalizePolygon(room.polygon);
    if (pts.length >= 3) {
      let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
      for (const p of pts) {
        minX = Math.min(minX, p.x);
        minY = Math.min(minY, p.y);
        maxX = Math.max(maxX, p.x);
        maxY = Math.max(maxY, p.y);
      }
      if (maxX > minX && maxY > minY) {
        return { x: minX, y: minY, width: maxX - minX, height: maxY - minY };
      }
    }
  }

  if (room.bbox?.length >= 4) {
    const [x, y, w, h] = room.bbox;
    if (w > 0 && h > 0) return { x, y, width: w, height: h };
  }

  if (room.markers?.length) {
    let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
    for (const m of room.markers) {
      minX = Math.min(minX, m.x - markerPad);
      minY = Math.min(minY, m.y - markerPad);
      maxX = Math.max(maxX, m.x + markerPad);
      maxY = Math.max(maxY, m.y + markerPad);
    }
    if (maxX > minX && maxY > minY) {
      return { x: minX, y: minY, width: maxX - minX, height: maxY - minY };
    }
  }

  return null;
}

function normalizePolygon(poly) {
  if (typeof poly[0] === 'number') {
    const pts = [];
    for (let i = 0; i + 1 < poly.length; i += 2) pts.push({ x: poly[i], y: poly[i + 1] });
    return pts;
  }
  return poly.map((p) => (Array.isArray(p) ? { x: p[0], y: p[1] } : { x: p.x, y: p.y }));
}

/** @param {import('./store.js').Project} project */
export function firstUnapprovedRoom(project) {
  return project.rooms.find((r) => !isRoomReviewed(r)) ?? null;
}

/** @param {import('./store.js').Project} project */
export function nextUnapprovedRoom(project, afterRoomId) {
  const rooms = project.rooms;
  const start = afterRoomId ? rooms.findIndex((r) => r.room_id === afterRoomId) + 1 : 0;
  for (let i = start; i < rooms.length; i++) {
    if (!isRoomReviewed(rooms[i])) return rooms[i];
  }
  for (let i = 0; i < start - 1; i++) {
    if (!isRoomReviewed(rooms[i])) return rooms[i];
  }
  return null;
}

export { FIXTURE_TYPES };
