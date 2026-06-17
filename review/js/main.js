import { BlueprintView } from './blueprint.js';
import { mountToolbarIcons } from './icons.js';
import { ProjectManager } from './projects.js';
import * as api from './api.js';
import {
  History,
  convertRoomToPolygon,
  createRoomAt,
  deleteRoom,
  ensureTrainingMeta,
  firstUnapprovedRoom,
  importFromAnnotations,
  insertPolygonVertex,
  isRoomLocked,
  markRoomModified,
  markTrainingExported,
  moveRoomLabel,
  newMarkerId,
  nextUnapprovedRoom,
  removePolygonVertex,
  renameRoomId,
  reopenRoom,
  rejectRoom,
  setRoomBBox,
  setRoomPolygon,
  updateRoomCounts,
} from './store.js';
import { countChangeDetail, logRoomEvent } from './history.js';
import { fi } from './i18n.js';
import { UI, syncProjectStatus } from './ui.js';
import { exportMaaraluettelo } from './maaraluettelo.js';
import { bindTrainingPrompt, maybeShowTrainingPrompt } from './training-prompt.js';

const els = {
  emptyState: document.getElementById('empty-state'),
  workspace: document.getElementById('workspace'),
  headerProjectName: document.getElementById('header-project-name'),
  headerRoomsStat: document.getElementById('header-rooms-stat'),
  headerProgressFill: document.getElementById('header-progress-fill'),
  headerProgressPct: document.getElementById('header-progress-pct'),
  detailStatusDot: document.getElementById('detail-status-dot'),
  detailStatusBadge: document.getElementById('detail-status-badge'),
  approvalCard: document.getElementById('approval-card'),
  approvalCardTitle: document.getElementById('approval-card-title'),
  approvalBy: document.getElementById('approval-by'),
  approvalDate: document.getElementById('approval-date'),
  approvalMeta: document.getElementById('approval-meta'),
  confBarFill: document.getElementById('conf-bar-fill'),
  confSummaryLabel: document.getElementById('conf-summary-label'),
  reviewerLabel: document.getElementById('reviewer-label'),
  processingOverlay: document.getElementById('processing-overlay'),
  processingBody: document.getElementById('processing-body'),
  processingProjectName: document.getElementById('processing-project-name'),
  processingStep: document.getElementById('processing-step'),
  processingPercent: document.getElementById('processing-percent'),
  processingFill: document.getElementById('processing-fill'),
  processingEta: document.getElementById('processing-eta'),
  processingSteps: document.getElementById('processing-steps'),
  processingErrorPanel: document.getElementById('processing-error-panel'),
  processingErrorTitle: document.getElementById('processing-error-title'),
  processingFailedStep: document.getElementById('processing-failed-step'),
  processingErrorMessage: document.getElementById('processing-error-message'),
  processingRetry: document.getElementById('processing-retry'),
  processingCancel: document.getElementById('processing-cancel'),
  projectName: document.getElementById('project-name'),
  uploadDate: document.getElementById('upload-date'),
  statFound: document.getElementById('stat-found'),
  statApproved: document.getElementById('stat-approved'),
  statRemaining: document.getElementById('stat-remaining'),
  progressPct: document.getElementById('progress-pct'),
  progressFill: document.getElementById('progress-fill'),
  projectStatus: document.getElementById('project-status'),
  projectTotals: document.getElementById('project-totals'),
  totalsNote: document.getElementById('totals-note'),
  roomList: document.getElementById('room-list'),
  detailLabel: document.getElementById('detail-label'),
  detailRoomId: document.getElementById('detail-room-id'),
  detailRoomType: document.getElementById('detail-room-type'),
  detailArea: document.getElementById('detail-area'),
  detailSource: document.getElementById('detail-source'),
  detailSourceVisible: document.getElementById('detail-source-visible'),
  detailReviewStatus: document.getElementById('detail-review-status'),
  detailApproval: document.getElementById('detail-approval'),
  aiToilet: document.getElementById('ai-toilet'),
  aiSink: document.getElementById('ai-sink'),
  aiUrinal: document.getElementById('ai-urinal'),
  finalToilet: document.getElementById('final-toilet'),
  finalSink: document.getElementById('final-sink'),
  finalUrinal: document.getElementById('final-urinal'),
  confRoom: document.getElementById('conf-room'),
  confBoundary: document.getElementById('conf-boundary'),
  confFixtures: document.getElementById('conf-fixtures'),
  confOcr: document.getElementById('conf-ocr'),
  confOverall: document.getElementById('conf-overall'),
  aiExplanation: document.getElementById('ai-explanation'),
  salesList: document.getElementById('sales-list'),
  reviewerName: document.getElementById('reviewer-name'),
  approvalNotes: document.getElementById('approval-notes'),
  approvalRecord: document.getElementById('approval-record'),
  btnApprove: document.getElementById('btn-approve'),
  btnNewProject: document.getElementById('btn-new-project'),
  btnNewEmpty: document.getElementById('btn-new-empty'),
  btnBrowseEmpty: document.getElementById('btn-browse-empty'),
  btnProjects: document.getElementById('btn-projects'),
  currentProjectLabel: document.getElementById('current-project-label'),
  btnExportJson: document.getElementById('btn-export-json'),
  btnExportDataset: document.getElementById('btn-export-dataset'),
  btnExportPdf: document.getElementById('btn-export-pdf'),
  btnExportExcel: document.getElementById('btn-export-excel'),
  btnExportMaara: document.getElementById('btn-export-maara'),
  btnOverflowMenu: document.getElementById('btn-overflow-menu'),
  overflowMenu: document.getElementById('overflow-menu'),
  totalToilet: document.getElementById('total-toilet'),
  totalSink: document.getElementById('total-sink'),
  totalUrinal: document.getElementById('total-urinal'),
  btnDevLoad: document.getElementById('btn-dev-load'),
  btnFit: document.getElementById('btn-fit'),
  btnToolSelect: document.getElementById('btn-tool-select'),
  btnToolPan: document.getElementById('btn-tool-pan'),
  btnAddRoom: document.getElementById('btn-add-room'),
  btnEditRoom: document.getElementById('btn-edit-room'),
  btnAddVertex: document.getElementById('btn-add-vertex'),
  btnAddToilet: document.getElementById('btn-add-toilet'),
  btnAddSink: document.getElementById('btn-add-sink'),
  btnAddUrinal: document.getElementById('btn-add-urinal'),
  btnDeleteMarker: document.getElementById('btn-delete-marker'),
  btnDeleteRoom: document.getElementById('btn-delete-room'),
  btnReopenRoom: document.getElementById('btn-reopen-room'),
  btnRejectRoom: document.getElementById('btn-reject-room'),
  btnConvertPolygon: document.getElementById('btn-convert-polygon'),
  btnRemoveVertex: document.getElementById('btn-remove-vertex'),
  btnShowAllRooms: document.getElementById('btn-show-all-rooms'),
  toolStatus: document.getElementById('tool-status'),
  lockedHint: document.getElementById('locked-hint'),
  roomHistoryList: document.getElementById('room-history-list'),
  editRoomId: document.getElementById('edit-room-id'),
  editRoomType: document.getElementById('edit-room-type'),
  btnUndo: document.getElementById('btn-undo'),
  btnRedo: document.getElementById('btn-redo'),
  selectedFixtureBlock: document.getElementById('selected-fixture-block'),
  markerTypeSelect: document.getElementById('marker-type-select'),
  btnPrevRoom: document.getElementById('btn-prev-room'),
  btnNextRoom: document.getElementById('btn-next-room'),
  fileAnnotations: document.getElementById('file-annotations'),
  fileBlueprint: document.getElementById('file-blueprint'),
  viewport: document.getElementById('viewport'),
  canvasWrap: document.getElementById('canvas-wrap'),
  blueprintImg: document.getElementById('blueprint-img'),
  overlay: document.getElementById('overlay'),
  modalProjects: document.getElementById('modal-projects'),
  modalCreate: document.getElementById('modal-create'),
  projectSearch: document.getElementById('project-search'),
  projectSwitcherList: document.getElementById('project-switcher-list'),
  btnNewFromSwitcher: document.getElementById('btn-new-from-switcher'),
  formCreate: document.getElementById('form-create-project'),
  createName: document.getElementById('create-name'),
  dropZone: document.getElementById('drop-zone'),
  btnPickFiles: document.getElementById('btn-pick-files'),
  createFiles: document.getElementById('create-files'),
  uploadFileList: document.getElementById('upload-file-list'),
  trainingExportText: document.getElementById('training-export-text'),
  modalTrainingPrompt: document.getElementById('modal-training-prompt'),
  trainingPromptBody: document.getElementById('training-prompt-body'),
  trainingPromptSuccess: document.getElementById('training-prompt-success'),
  trainingPromptError: document.getElementById('training-prompt-error'),
  trainingPromptApproved: document.getElementById('training-prompt-approved'),
  trainingPromptRejected: document.getElementById('training-prompt-rejected'),
  trainingPromptToilet: document.getElementById('training-prompt-toilet'),
  trainingPromptSink: document.getElementById('training-prompt-sink'),
  trainingPromptUrinal: document.getElementById('training-prompt-urinal'),
  trainingPromptActions: document.getElementById('training-prompt-actions'),
  trainingPromptSuccessActions: document.getElementById('training-prompt-success-actions'),
  trainingPromptErrorActions: document.getElementById('training-prompt-error-actions'),
  trainingPromptErrorMsg: document.getElementById('training-prompt-error-detail'),
  trainingSuccessStats: document.getElementById('training-success-stats'),
  btnTrainingExportConfirm: document.getElementById('btn-training-export-confirm'),
  btnTrainingDismiss: document.getElementById('btn-training-dismiss'),
  btnTrainingSuccessClose: document.getElementById('btn-training-success-close'),
  btnTrainingErrorClose: document.getElementById('btn-training-error-close'),
};

const ui = new UI(els);
const view = new BlueprintView(els.viewport, els.canvasWrap, els.blueprintImg, els.overlay);
const undoHistory = new History();

/** @type {import('./store.js').Project|null} */
let project = null;
let selectedRoomId = null;
let selectedMarkerId = null;
/** @type {'select'|'pan'|'add-room'|'edit-room'|'add-vertex'|'remove-vertex'|'add-toilet'|'add-sink'|'add-urinal'|'delete'} */
let activeTool = 'select';
let blueprintObjectUrl = null;
let saveTimer = null;
let showAllRooms = false;

const LOCKED_RESET_TOOLS = new Set([
  'add-room', 'edit-room', 'add-vertex', 'remove-vertex',
  'add-toilet', 'add-sink', 'add-urinal', 'delete',
]);

function reviewer() {
  return els.reviewerName?.value.trim() || 'Tarkistaja';
}

function toggleOverflowMenu(force) {
  if (!els.overflowMenu) return;
  const open = force ?? els.overflowMenu.classList.contains('hidden');
  els.overflowMenu.classList.toggle('hidden', !open);
}

function closeOverflowMenu() {
  els.overflowMenu?.classList.add('hidden');
}

function trackCounts(room, before) {
  updateRoomCounts(room);
  const detail = countChangeDetail(before, room.final_counts);
  if (detail) {
    logRoomEvent(room, reviewer(), 'counts_changed', detail);
  }
}

function showWorkspace() {
  els.emptyState.classList.add('hidden');
  els.workspace.classList.remove('hidden');
}

let projectMgr;
try {
  projectMgr = new ProjectManager(els, {
  async onProjectLoaded(id, rec, review, imgURL) {
    project = review;
    for (const r of project.rooms) {
      if (!r.history) r.history = [];
      if (!Array.isArray(r.markers)) r.markers = [];
    }
    ensureTrainingMeta(project);
    project.meta.name = rec.project_name;
    project.meta.uploaded_at = rec.created_at;
    if (blueprintObjectUrl?.startsWith('blob:')) URL.revokeObjectURL(blueprintObjectUrl);
    await view.loadImage(imgURL);
    const initial = firstUnapprovedRoom(project) ?? project.rooms[0] ?? null;
    selectedRoomId = initial?.room_id ?? null;
    selectedMarkerId = null;
    showAllRooms = false;
    setTool('select');
    undoHistory.stack = [];
    undoHistory.future = [];
    els.emptyState.classList.add('hidden');
    els.currentProjectLabel.textContent = project.meta.name;
    ui.renderHeader(project);
    ui.setMaaraExportEnabled(project);
    showWorkspace();
    refresh({ zoom: true });
    historyURL(id);
    checkTrainingCompletionPrompt();
  },
  onProjectRenamed(name) {
    if (project) project.meta.name = name;
    if (project) ui.renderHeader(project);
    refresh();
  },
  onProjectClosed() {
    project = null;
    els.workspace.classList.add('hidden');
    els.emptyState.classList.remove('hidden');
    els.currentProjectLabel.textContent = 'Valitse projekti';
    if (els.btnProjects) els.btnProjects.disabled = true;
    window.history.replaceState({}, '', location.pathname);
  },
});
} catch (err) {
  console.error('Cleor init failed', err);
  alert(`Cleor käynnistys epäonnistui: ${err.message}\n\nPäivitä sivu (Ctrl+Shift+R).`);
}

function scheduleSave() {
  if (!projectMgr.currentProjectId || !project) return;
  clearTimeout(saveTimer);
  saveTimer = setTimeout(async () => {
    syncProjectStatus(project);
    try {
      await projectMgr.saveReview(project);
    } catch (err) {
      console.warn('Save failed', err);
    }
  }, 800);
}

async function saveReviewNow() {
  if (!projectMgr.currentProjectId || !project) return;
  clearTimeout(saveTimer);
  syncProjectStatus(project);
  await projectMgr.saveReview(project);
}

function checkTrainingCompletionPrompt() {
  if (!project || !projectMgr.currentProjectId) return;
  ensureTrainingMeta(project);
  maybeShowTrainingPrompt(project, projectMgr.currentProjectId, els, saveReviewNow);
}

function currentRoom() {
  return project?.rooms.find((r) => r.room_id === selectedRoomId) ?? null;
}

function refresh({ zoom = false } = {}) {
  if (!project) return;
  syncProjectStatus(project);
  ui.renderProject(project);
  ui.setMaaraExportEnabled(project);

  ui.renderRoomList(project, selectedRoomId);
  const room = currentRoom();
  const locked = isRoomLocked(room);
  if (locked && LOCKED_RESET_TOOLS.has(activeTool)) {
    activeTool = 'select';
    view.setTool('select');
  }
  ui.setToolbarEnabled(!!project);
  const canEditMarkers = ui.setEditingToolsEnabled(!!project, locked, !!room);
  ui.renderRoomDetail(room, selectedMarkerId);
  if (!view.isDragging) {
    view.render(project.rooms, selectedRoomId, selectedMarkerId, canEditMarkers, showAllRooms);
  }
  ui.setActiveTool(activeTool);
  ui.setShowAllButton(showAllRooms, !!project);
  ui.setHistoryButtons(undoHistory.canUndo, undoHistory.canRedo);
  updateRoomNavButtons();
  if (zoom) zoomToSelectedRoom();
  scheduleSave();
  checkTrainingCompletionPrompt();
}

function zoomToSelectedRoom() {
  const room = currentRoom();
  if (room) view.fitToRoom(room);
  else view.fit();
}

function updateRoomNavButtons() {
  if (!project?.rooms.length) {
    els.btnPrevRoom.disabled = true;
    els.btnNextRoom.disabled = true;
    return;
  }
  els.btnPrevRoom.disabled = project.rooms.length <= 1;
  els.btnNextRoom.disabled = project.rooms.length <= 1;
}

function snapshot() {
  if (project) undoHistory.push(project);
}

function selectRoom(roomId) {
  selectedRoomId = roomId;
  selectedMarkerId = null;
  refresh({ zoom: true });
}

function setTool(tool) {
  activeTool = tool;
  view.setTool(tool);
  ui.setActiveTool(tool);
  if (project) refresh({ zoom: false });
}

function addMarkerAt(x, y, type) {
  const room = currentRoom();
  if (!room || isRoomLocked(room)) return;
  const before = { ...room.final_counts };
  snapshot();
  const marker = {
    id: newMarkerId(),
    type,
    x,
    y,
    source: 'user',
    room_id: room.room_id,
  };
  room.markers.push(marker);
  selectedMarkerId = marker.id;
  trackCounts(room, before);
  markRoomModified(room);
  refresh();
}

function removeMarker(markerId) {
  const room = currentRoom();
  if (!room || isRoomLocked(room)) return;
  const exists = room.markers.some((m) => m.id === markerId);
  if (!exists) return;
  const before = { ...room.final_counts };
  snapshot();
  room.markers = room.markers.filter((m) => m.id !== markerId);
  if (selectedMarkerId === markerId) selectedMarkerId = null;
  trackCounts(room, before);
  markRoomModified(room);
  refresh();
}

function navigateRoom(delta) {
  if (!project?.rooms.length) return;
  const idx = project.rooms.findIndex((r) => r.room_id === selectedRoomId);
  const base = idx < 0 ? 0 : idx;
  const nextIdx = (base + delta + project.rooms.length) % project.rooms.length;
  selectRoom(project.rooms[nextIdx].room_id);
}

function selectMarker(markerId, opts = {}) {
  if (activeTool !== 'select' && !opts.deferRefresh) setTool('select');
  selectedMarkerId = markerId;
  if (opts.deferRefresh) {
    view.updateMarkerSelection(markerId);
    ui.renderRoomDetail(currentRoom(), markerId);
    return;
  }
  refresh({ zoom: false });
}

view.onMarkerSelect = (id, opts) => selectMarker(id, opts);

view.onMarkerDelete = (id) => removeMarker(id);

view.onMarkerDrag = (id, x, y, commit) => {
  const room = currentRoom();
  if (!room) return;
  const m = room.markers.find((mk) => mk.id === id);
  if (!m) return;
  m.x = x;
  m.y = y;
  m.source = 'user';
  if (!commit) return;
  snapshot();
  const before = { ...room.final_counts };
  updateRoomCounts(room);
  markRoomModified(room);
  refresh({ zoom: false });
};

view.onImageClick = (x, y, type) => addMarkerAt(x, y, type);

view.onRoomSelect = (roomId) => {
  if (roomId !== selectedRoomId) selectRoom(roomId);
};

view.onAddRoom = (x, y) => {
  if (!project) return;
  snapshot();
  const created = createRoomAt(project, x, y);
  logRoomEvent(created, reviewer(), 'added', '');
  selectedRoomId = created.room_id;
  selectedMarkerId = null;
  refresh({ zoom: true });
};

view.onRoomLabelDrag = (roomId, x, y, commit) => {
  const room = project?.rooms.find((r) => r.room_id === roomId);
  if (!room || isRoomLocked(room) || !commit) return;
  snapshot();
  moveRoomLabel(room, x, y);
  markRoomModified(room);
  refresh({ zoom: false });
};

view.onRoomBBoxChange = (roomId, bbox, commit, moveContents) => {
  const room = project?.rooms.find((r) => r.room_id === roomId);
  if (!room || isRoomLocked(room) || !commit) return;
  snapshot();
  const [ox, oy] = room.bbox;
  setRoomBBox(room, bbox);
  if (moveContents) {
    const dx = bbox[0] - ox;
    const dy = bbox[1] - oy;
    if (room.label_x != null) {
      room.label_x += dx;
      room.label_y += dy;
    } else {
      room.label_x = bbox[0] + bbox[2] / 2;
      room.label_y = bbox[1] + bbox[3] / 2;
    }
    for (const m of room.markers) {
      m.x += dx;
      m.y += dy;
    }
  }
  markRoomModified(room);
  refresh({ zoom: false });
};

view.onPolygonChange = (roomId, polygon, commit, moveAll) => {
  const room = project?.rooms.find((r) => r.room_id === roomId);
  if (!room || isRoomLocked(room) || !commit) return;
  snapshot();
  const [ox, oy] = room.bbox;
  setRoomPolygon(room, polygon);
  if (moveAll) {
    const dx = room.bbox[0] - ox;
    const dy = room.bbox[1] - oy;
    if (room.label_x != null) {
      room.label_x += dx;
      room.label_y += dy;
    }
    for (const m of room.markers) {
      m.x += dx;
      m.y += dy;
    }
  }
  markRoomModified(room);
  refresh({ zoom: false });
};

view.onPolygonAddVertex = (roomId, x, y) => {
  const room = project?.rooms.find((r) => r.room_id === roomId);
  if (!room || isRoomLocked(room)) return;
  snapshot();
  insertPolygonVertex(room, x, y);
  markRoomModified(room);
  refresh({ zoom: false });
};

function deleteCurrentRoom() {
  const room = currentRoom();
  if (!room || isRoomLocked(room) || !project) return;
  const name = room.label || room.room_id;
  if (!confirm(fi.deleteRoomConfirm(name))) return;
  snapshot();
  logRoomEvent(room, reviewer(), 'deleted', '');
  deleteRoom(project, room.room_id);
  const next = project.rooms[0] ?? null;
  selectedRoomId = next?.room_id ?? null;
  selectedMarkerId = null;
  refresh({ zoom: !!selectedRoomId });
}

function applyRoomIdEdit() {
  const room = currentRoom();
  if (!room || isRoomLocked(room) || !els.editRoomId) return;
  const newId = els.editRoomId.value.trim();
  if (!newId || newId.toUpperCase() === room.room_id) return;
  if (project.rooms.some((r) => r !== room && r.room_id.toUpperCase() === newId.toUpperCase())) {
    alert(fi.roomIdInUse(newId));
    els.editRoomId.value = room.room_id;
    return;
  }
  snapshot();
  const oldId = room.room_id;
  if (!renameRoomId(project, room, newId)) return;
  if (selectedRoomId === oldId) selectedRoomId = room.room_id;
  markRoomModified(room);
  refresh();
}

function applyRoomTypeEdit() {
  const room = currentRoom();
  if (!room || isRoomLocked(room) || !els.editRoomType) return;
  const t = els.editRoomType.value;
  if (room.room_type === t) return;
  snapshot();
  room.room_type = t;
  markRoomModified(room);
  refresh();
}

function removeSelectedVertex() {
  const room = currentRoom();
  if (!room) return;
  const idx = view.selectedVertexIndex;
  if (idx == null) return;
  removeVertexAt(room.room_id, idx);
}

view.onPolygonRemoveVertex = (roomId, idx) => removeVertexAt(roomId, idx);

function convertToPolygon() {
  const room = currentRoom();
  if (!room || isRoomLocked(room)) return;
  snapshot();
  convertRoomToPolygon(room);
  markRoomModified(room);
  setTool('edit-room');
}

function removeVertexAt(roomId, idx) {
  const room = project?.rooms.find((r) => r.room_id === roomId);
  if (!room || isRoomLocked(room)) return;
  snapshot();
  if (!removePolygonVertex(room, idx)) return;
  view.selectedVertexIndex = null;
  markRoomModified(room);
  refresh({ zoom: false });
}

function reopenCurrentRoom() {
  const room = currentRoom();
  if (!room || !isRoomLocked(room)) return;
  if (!confirm(fi.reopenConfirm)) return;
  snapshot();
  const name = reviewer();
  reopenRoom(room);
  logRoomEvent(room, name, 'reopened', '');
  refresh();
}

function toggleShowAllRooms() {
  showAllRooms = !showAllRooms;
  refresh({ zoom: false });
}

function deleteSelectedMarker() {
  if (!selectedMarkerId) return;
  removeMarker(selectedMarkerId);
}

function changeMarkerType(type) {
  const room = currentRoom();
  if (!room || !selectedMarkerId || isRoomLocked(room)) return;
  const m = room.markers.find((mk) => mk.id === selectedMarkerId);
  if (!m || m.type === type) return;
  const before = { ...room.final_counts };
  snapshot();
  m.type = type;
  m.source = 'user';
  trackCounts(room, before);
  markRoomModified(room);
  refresh({ zoom: false });
}

function rejectCurrentRoom() {
  const room = currentRoom();
  if (!room || isRoomLocked(room)) return;
  const name = els.reviewerName.value.trim();
  if (!name) {
    alert(fi.enterReviewer);
    els.reviewerName.focus();
    return;
  }
  if (!confirm(fi.rejectConfirm)) return;
  snapshot();
  rejectRoom(room, 'false_bathroom');
  logRoomEvent(room, name, 'rejected', 'false_bathroom');
  const rejectedId = room.room_id;
  const next = nextUnapprovedRoom(project, rejectedId);
  if (next) selectRoom(next.room_id);
  else {
    refresh();
    view.fit();
  }
}

function approveRoom() {
  const room = currentRoom();
  if (!room || isRoomLocked(room)) return;
  const name = els.reviewerName.value.trim();
  if (!name) {
    alert(fi.enterReviewer);
    els.reviewerName.focus();
    return;
  }
  snapshot();
  updateRoomCounts(room);
  const wasReopened = !!room.reopened;
  room.approval = {
    approved: true,
    approved_by: name,
    approved_at: new Date().toISOString(),
    notes: els.approvalNotes.value.trim(),
  };
  room.approval_modified = false;
  room.reopened = false;
  logRoomEvent(room, name, wasReopened ? 'approved_again' : 'approved', '');
  const approvedId = room.room_id;
  const next = nextUnapprovedRoom(project, approvedId);
  if (next) selectRoom(next.room_id);
  else {
    refresh();
    view.fit();
  }
}

async function devLoad() {
  els.fileAnnotations.value = '';
  els.fileBlueprint.value = '';
  els.fileAnnotations.click();
  els.fileAnnotations.onchange = () => {
    if (els.fileAnnotations.files?.[0]) els.fileBlueprint.click();
  };
  els.fileBlueprint.onchange = async () => {
    const annFile = els.fileAnnotations.files?.[0];
    const imgFile = els.fileBlueprint.files?.[0];
    if (!annFile || !imgFile) return;
    const annotations = JSON.parse(await annFile.text());
    project = importFromAnnotations(annotations, annFile.name.replace(/\.json$/i, ''), imgFile.name);
    for (const r of project.rooms) {
      if (!r.history) r.history = [];
    }
    if (blueprintObjectUrl?.startsWith('blob:')) URL.revokeObjectURL(blueprintObjectUrl);
    blueprintObjectUrl = URL.createObjectURL(imgFile);
    await view.loadImage(blueprintObjectUrl);
    const initial = firstUnapprovedRoom(project) ?? project.rooms[0] ?? null;
    selectedRoomId = initial?.room_id ?? null;
    selectedMarkerId = null;
    setTool('select');
    els.emptyState.classList.add('hidden');
    els.currentProjectLabel.textContent = project.meta.name + ' (dev)';
    ui.renderHeader(project);
    showWorkspace();
    refresh({ zoom: true });
  };
}

function exportJson() {
  if (!project) return;
  syncProjectStatus(project);
  const blob = new Blob([JSON.stringify(project, null, 2)], { type: 'application/json' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = `${project.meta.name.replace(/\s+/g, '-')}-approved.json`;
  a.click();
}

function exportPng() {
  if (!els.blueprintImg.naturalWidth) return;
  const canvas = document.createElement('canvas');
  canvas.width = els.blueprintImg.naturalWidth;
  canvas.height = els.blueprintImg.naturalHeight;
  const ctx = canvas.getContext('2d');
  ctx.drawImage(els.blueprintImg, 0, 0);
  const svgData = new XMLSerializer().serializeToString(els.overlay);
  const img = new Image();
  const url = URL.createObjectURL(new Blob([svgData], { type: 'image/svg+xml;charset=utf-8' }));
  img.onload = () => {
    ctx.drawImage(img, 0, 0);
    URL.revokeObjectURL(url);
    const a = document.createElement('a');
    a.href = canvas.toDataURL('image/png');
    a.download = `${project?.meta.name || 'blueprint'}-reviewed.png`;
    a.click();
  };
  img.src = url;
}

function exportMaara() {
  if (!project) return;
  try {
    exportMaaraluettelo(project, 'html');
  } catch (err) {
    alert(err.message || fi.maaraExportBlocked);
  }
}

function exportExcel() {
  if (!project) return;
  try {
    exportMaaraluettelo(project, 'csv');
  } catch (err) {
    alert(err.message || fi.maaraExportBlocked);
  }
}

async function exportTrainingDataset() {
  if (!projectMgr.currentProjectId) return;
  closeOverflowMenu();
  try {
    const result = await api.exportTrainingDataset(projectMgr.currentProjectId);
    if (project) {
      markTrainingExported(project, { version: result.version });
      refresh({ zoom: false });
    }
    const n = (result?.approved ?? 0) + (result?.rejected ?? 0);
    const ver = result?.version ? ` (${result.version})` : '';
    alert(`Koulutusdata viety${ver}: ${n} näytettä (datasets/cleor/)`);
  } catch (err) {
    alert(err.message || fi.trainingExportFailed);
  }
}

function historyURL(id) {
  const url = new URL(location.href);
  url.searchParams.set('project', id);
  window.history.replaceState({ projectId: id }, '', url);
}

els.btnDevLoad.onclick = () => { closeOverflowMenu(); devLoad(); };
els.btnExportJson.onclick = () => { closeOverflowMenu(); exportJson(); };
els.btnExportDataset.onclick = () => { exportTrainingDataset(); };
els.btnExportPdf.onclick = exportPng;
els.btnExportExcel.onclick = exportExcel;
els.btnExportMaara.onclick = exportMaara;
els.btnOverflowMenu?.addEventListener('click', (e) => {
  e.stopPropagation();
  toggleOverflowMenu();
});
document.addEventListener('click', () => closeOverflowMenu());
els.overflowMenu?.addEventListener('click', (e) => e.stopPropagation());
els.btnFit.onclick = () => view.fit();
els.btnToolSelect.onclick = () => setTool('select');
els.btnToolPan.onclick = () => setTool('pan');
els.btnAddRoom.onclick = () => setTool('add-room');
els.btnEditRoom.onclick = () => setTool('edit-room');
els.btnAddVertex.onclick = () => setTool('add-vertex');
els.btnAddToilet.onclick = () => setTool('add-toilet');
els.btnAddSink.onclick = () => setTool('add-sink');
els.btnAddUrinal.onclick = () => setTool('add-urinal');
els.btnDeleteMarker.onclick = () => setTool('delete');
els.btnDeleteRoom.onclick = deleteCurrentRoom;
els.btnApprove.onclick = approveRoom;
els.btnRejectRoom.onclick = rejectCurrentRoom;
els.btnReopenRoom.onclick = reopenCurrentRoom;
els.btnConvertPolygon.onclick = convertToPolygon;
els.btnRemoveVertex.onclick = () => setTool('remove-vertex');
els.btnShowAllRooms.onclick = toggleShowAllRooms;
els.editRoomId?.addEventListener('change', applyRoomIdEdit);
els.editRoomId?.addEventListener('blur', applyRoomIdEdit);
els.editRoomType?.addEventListener('change', applyRoomTypeEdit);
els.markerTypeSelect.onchange = () => changeMarkerType(els.markerTypeSelect.value);
els.btnPrevRoom.onclick = () => navigateRoom(-1);
els.btnNextRoom.onclick = () => navigateRoom(1);

els.btnUndo.onclick = () => {
  const prev = undoHistory.undo(project);
  if (prev) { project = prev; refresh(); }
};
els.btnRedo.onclick = () => {
  const next = undoHistory.redo(project);
  if (next) { project = next; refresh(); }
};

els.roomList.addEventListener('click', (e) => {
  const li = e.target.closest('li[data-room-id]');
  if (li) selectRoom(li.dataset.roomId);
});

document.querySelectorAll('.tab').forEach((tab) => {
  tab.addEventListener('click', () => {
    document.querySelectorAll('.tab').forEach((t) => t.classList.remove('active'));
    document.querySelectorAll('.tab-panel').forEach((p) => p.classList.remove('active'));
    tab.classList.add('active');
    document.getElementById(`tab-${tab.dataset.tab}`).classList.add('active');
  });
});

document.addEventListener('keydown', (e) => {
  if (e.key === 'Delete' || e.key === 'Backspace') {
    if (document.activeElement?.tagName === 'INPUT' || document.activeElement?.tagName === 'TEXTAREA' || document.activeElement?.tagName === 'SELECT') return;
    if (activeTool === 'select' && selectedMarkerId) {
      e.preventDefault();
      deleteSelectedMarker();
    } else if ((activeTool === 'select' || activeTool === 'remove-vertex') && view.selectedVertexIndex != null) {
      e.preventDefault();
      removeSelectedVertex();
    }
  }
  if (e.key === 'v' || e.key === 'V') {
    if (document.activeElement?.tagName === 'INPUT' || document.activeElement?.tagName === 'TEXTAREA') return;
    setTool('select');
  }
  if ((e.ctrlKey || e.metaKey) && e.key === 'z') {
    e.preventDefault();
    const prev = undoHistory.undo(project);
    if (prev) { project = prev; refresh(); }
  }
  if ((e.ctrlKey || e.metaKey) && e.key === 'y') {
    e.preventDefault();
    const next = undoHistory.redo(project);
    if (next) { project = next; refresh(); }
  }
});

// Open project from URL ?project=project_001
(async () => {
  if (!projectMgr) return;
  const id = new URLSearchParams(location.search).get('project');
  if (id) {
    try {
      await projectMgr.openProject(id);
    } catch (err) {
      console.warn('Could not open project from URL', err);
    }
  }
})();

view.setTool('select');
mountToolbarIcons();

bindTrainingPrompt(els, () => ({
  project,
  projectId: projectMgr.currentId,
  saveReview: saveReviewNow,
  onUpdated: () => refresh({ zoom: false }),
}));
