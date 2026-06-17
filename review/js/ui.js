import { countMarkers, pct, projectProgress, syncProjectStatus, updateRoomCounts, isRoomLocked, isRoomRejected, isProjectReviewComplete, hasEditablePolygon, roomListStatus, projectFixtureTotals, allRoomsApproved, trainingExportStatusText } from './store.js';
import { fi, formatFiDateShort } from './i18n.js';
import { formatHistoryLine, visibleHistoryEntries, historyEntryMeta } from './history.js';

function formatRoomsReviewed(reviewed, total) {
  return `${reviewed ?? 0} / ${total ?? 0} tarkistettu`;
}

function roomStatusDisplay(room) {
  if (isRoomLocked(room)) {
    return { dotClass: 'approved', badge: fi.approvedCheck, badgeClass: 'status-approved' };
  }
  if (isRoomRejected(room)) {
    return { dotClass: 'red', badge: fi.rejectRoom, badgeClass: 'status-problem' };
  }
  if (room.reopened) {
    return { dotClass: 'reopened', badge: fi.reopened, badgeClass: 'status-reopened' };
  }
  if (room.approval_modified) {
    return { dotClass: 'yellow', badge: fi.modifiedNeedsApproval, badgeClass: 'status-pending' };
  }
  if (room.review_status === 'red') {
    const rejected = (room.history || []).some((e) => e.action === 'rejected');
    return {
      dotClass: 'red',
      badge: rejected ? fi.rejectRoom : fi.detectionProblem,
      badgeClass: 'status-problem',
    };
  }
  return {
    dotClass: room.review_status || 'yellow',
    badge: fi.needsReview,
    badgeClass: 'status-pending',
  };
}

function reliabilityLevel(overall) {
  if (overall >= 0.75) return { levelClass: 'high', label: fi.highReliability };
  if (overall >= 0.5) return { levelClass: 'medium', label: fi.mediumReliability };
  return { levelClass: 'low', label: fi.lowReliability };
}

function displayField(value, emptyText = fi.notDetected) {
  const missing = value == null || value === '' || value === '—';
  return { text: missing ? emptyText : String(value), empty: missing };
}

function setFieldEl(el, value, emptyText = fi.notDetected) {
  if (!el) return;
  const { text, empty } = displayField(value, emptyText);
  el.textContent = text;
  el.classList.toggle('empty-field', empty);
}

const TOOL_BUTTONS = {
  select: 'btnToolSelect',
  pan: 'btnToolPan',
  'add-room': 'btnAddRoom',
  'edit-room': 'btnEditRoom',
  'add-vertex': 'btnAddVertex',
  'remove-vertex': 'btnRemoveVertex',
  'add-toilet': 'btnAddToilet',
  'add-sink': 'btnAddSink',
  'add-urinal': 'btnAddUrinal',
  delete: 'btnDeleteMarker',
};

const TOOL_LABELS = {
  select: fi.select,
  pan: fi.toolPan,
  'add-room': fi.addRoom,
  'edit-room': fi.toolEditRoom,
  'add-vertex': fi.toolAddVertex,
  'remove-vertex': fi.toolRemoveVertex,
  'add-toilet': fi.addToilet,
  'add-sink': fi.addSink,
  'add-urinal': fi.addUrinal,
  delete: fi.toolDeleteFixture,
};

export class UI {
  constructor(el) {
    this.el = el;
  }

  renderProject(project) {
    const prog = projectProgress(project);
    const allApproved = allRoomsApproved(project);
    const complete = isProjectReviewComplete(project);

    if (this.el.projectName) this.el.projectName.textContent = project.meta.name;
    if (this.el.uploadDate) {
      this.el.uploadDate.textContent = new Date(project.meta.uploaded_at).toLocaleString('fi-FI', {
        day: 'numeric', month: 'numeric', year: 'numeric',
        hour: '2-digit', minute: '2-digit',
      });
    }
    if (this.el.statFound) this.el.statFound.textContent = String(prog.total);
    if (this.el.statApproved) this.el.statApproved.textContent = String(prog.approved);
    if (this.el.statRemaining) this.el.statRemaining.textContent = String(prog.remaining);
    if (this.el.progressPct) this.el.progressPct.textContent = `${prog.percent}%`;
    if (this.el.progressFill) this.el.progressFill.style.width = `${prog.percent}%`;

    if (this.el.projectStatus) {
      const statusEl = this.el.projectStatus;
      if (project.meta.status === 'approved') {
        statusEl.textContent = fi.projectApproved;
        statusEl.className = 'status-pill approved';
      } else {
        statusEl.textContent = fi.reviewRequired;
        statusEl.className = 'status-pill review-required';
      }
    }

    const totals = projectFixtureTotals(project);
    if (this.el.totalToilet) this.el.totalToilet.textContent = String(totals.toilet);
    if (this.el.totalSink) this.el.totalSink.textContent = String(totals.sink);
    if (this.el.totalUrinal) this.el.totalUrinal.textContent = String(totals.urinal);
    if (this.el.projectTotals) {
      this.el.projectTotals.classList.toggle('totals-approved', allApproved);
    }
    if (this.el.totalsNote) {
      if (complete) {
        this.el.totalsNote.textContent = fi.totalsComplete;
        this.el.totalsNote.className = 'totals-note totals-complete';
      } else {
        this.el.totalsNote.textContent = fi.totalsPartial;
        this.el.totalsNote.className = 'totals-note totals-warning';
      }
    }

    if (this.el.trainingExportText) {
      this.el.trainingExportText.textContent = trainingExportStatusText(project);
      this.el.trainingExportText.className = project.meta.training_export?.exported
        ? 'training-export-status exported'
        : 'training-export-status not-exported';
    }

    this.renderHeader(project);
  }

  renderHeader(project) {
    if (!project) return;
    const prog = projectProgress(project);
    if (this.el.headerProjectName) this.el.headerProjectName.textContent = project.meta.name;
    if (this.el.headerRoomsStat) {
      const reviewed = prog.reviewed ?? prog.approved ?? 0;
      this.el.headerRoomsStat.textContent = formatRoomsReviewed(reviewed, prog.total);
    }
    if (this.el.headerProgressFill) this.el.headerProgressFill.style.width = `${prog.percent}%`;
    if (this.el.headerProgressPct) this.el.headerProgressPct.textContent = `${prog.percent}%`;
    if (this.el.currentProjectLabel) {
      this.el.currentProjectLabel.textContent = project.meta.name;
    }
    if (this.el.btnProjects) this.el.btnProjects.disabled = false;
  }

  renderRoomList(project, selectedId) {
    this.el.roomList.innerHTML = '';
    for (const room of project.rooms) {
      const li = document.createElement('li');
      li.dataset.roomId = room.room_id;
      if (room.room_id === selectedId) li.classList.add('active');

      const { dotClass, showCheck } = roomListStatus(room);
      if (isRoomLocked(room)) li.classList.add('approved-room');
      if (room.reopened) li.classList.add('reopened-room');

      const dot = document.createElement('span');
      dot.className = `status-dot room-list-dot ${dotClass}`;

      const header = document.createElement('div');
      header.className = 'room-card-header';

      const name = document.createElement('span');
      name.className = 'room-card-name';
      name.textContent = room.label || room.room_id;

      header.append(name);
      if (showCheck) {
        const check = document.createElement('span');
        check.className = 'room-card-check';
        check.textContent = '✓';
        check.title = 'Hyväksytty';
        header.appendChild(check);
      }

      const counts = document.createElement('div');
      counts.className = 'room-card-counts';
      const c = room.final_counts;
      counts.innerHTML = `WC <strong>${c.toilet}</strong> · Allas <strong>${c.sink}</strong> · Urinaali <strong>${c.urinal}</strong>`;

      li.append(dot, header, counts);
      this.el.roomList.appendChild(li);
      if (room.room_id === selectedId) {
        requestAnimationFrame(() => li.scrollIntoView({ block: 'nearest', behavior: 'smooth' }));
      }
    }
  }

  renderRoomDetail(room, selectedMarkerId = null) {
    if (!room) {
      if (this.el.detailLabel) this.el.detailLabel.textContent = fi.selectRoom;
      this._setRoomEditEnabled(false);
      this.el.selectedFixtureBlock?.classList.add('hidden');
      this._renderReviewActions(null, false);
      return;
    }

    const locked = isRoomLocked(room);
    const canEdit = !locked;
    const status = roomStatusDisplay(room);
    const overall = room.confidence?.overall ?? 0;
    const rel = reliabilityLevel(overall);

    if (this.el.detailStatusDot) {
      this.el.detailStatusDot.className = `status-dot detail-header-dot ${status.dotClass}`;
    }
    if (this.el.detailLabel) this.el.detailLabel.textContent = room.label || room.room_id;
    if (this.el.detailStatusBadge) {
      this.el.detailStatusBadge.textContent = status.badge;
      this.el.detailStatusBadge.className = `detail-status-badge ${status.badgeClass}`;
    }
    if (this.el.detailRoomId) this.el.detailRoomId.textContent = room.room_id;
    setFieldEl(this.el.detailRoomType, room.room_type);
    if (this.el.detailArea) {
      const area = room.area_sqm ? `${room.area_sqm} m²` : null;
      setFieldEl(this.el.detailArea, area);
    }
    if (this.el.detailSource) this.el.detailSource.textContent = room.detection_source;
    setFieldEl(this.el.detailSourceVisible, room.detection_source);

    updateRoomCounts(room);
    if (this.el.finalToilet) this.el.finalToilet.textContent = String(room.final_counts.toilet);
    if (this.el.finalSink) this.el.finalSink.textContent = String(room.final_counts.sink);
    if (this.el.finalUrinal) this.el.finalUrinal.textContent = String(room.final_counts.urinal);
    if (this.el.aiToilet) this.el.aiToilet.textContent = String(room.ai_counts.toilet);
    if (this.el.aiSink) this.el.aiSink.textContent = String(room.ai_counts.sink);
    if (this.el.aiUrinal) this.el.aiUrinal.textContent = String(room.ai_counts.urinal);

    if (this.el.confBarFill) {
      this.el.confBarFill.className = `conf-bar-fill ${rel.levelClass}`;
      this.el.confBarFill.style.width = `${Math.round(overall * 100)}%`;
    }
    if (this.el.confSummaryLabel) {
      this.el.confSummaryLabel.textContent = rel.label;
      this.el.confSummaryLabel.className = `conf-level-label ${rel.levelClass}`;
    }
    if (this.el.confOverall) {
      this.el.confOverall.textContent = pct(overall);
      this.el.confOverall.className = `conf-level-pct ${rel.levelClass}`;
    }
    if (this.el.confRoom) this.el.confRoom.textContent = pct(room.confidence.room);
    if (this.el.confBoundary) this.el.confBoundary.textContent = pct(room.confidence.boundary);
    if (this.el.confFixtures) this.el.confFixtures.textContent = pct(room.confidence.fixtures);
    if (this.el.confOcr) this.el.confOcr.textContent = pct(room.confidence.ocr);
    if (this.el.aiExplanation) {
      this.el.aiExplanation.textContent = room.ai_explanation || '';
      this.el.aiExplanation.classList.toggle('hidden', !room.ai_explanation);
    }

    this._renderReviewActions(room, locked);
    this._setRoomEditEnabled(canEdit, room);
    this.renderLockedHint(locked);
    this.renderSales(room);
    this.renderHistory(room);
    this.renderSelectedFixture(room, selectedMarkerId);
  }

  _renderReviewActions(room, locked) {
    const hasRoom = !!room;
    const rejected = isRoomRejected(room);
    const canReview = hasRoom && !locked && !rejected;
    const canReopen = hasRoom && (locked || rejected);

    this.el.btnApprove?.classList.toggle('hidden', !canReview);
    this.el.btnRejectRoom?.classList.toggle('hidden', !canReview);
    this.el.btnReopenRoom?.classList.toggle('hidden', !canReopen);

    if (this.el.btnApprove) this.el.btnApprove.disabled = !canReview;
    if (this.el.btnRejectRoom) this.el.btnRejectRoom.disabled = !canReview;
    if (this.el.btnReopenRoom) this.el.btnReopenRoom.disabled = !canReopen;

    const showReviewer = canReview;
    this.el.reviewerName?.classList.toggle('hidden', !showReviewer);
    this.el.reviewerLabel?.classList.toggle('hidden', !showReviewer);
    this.el.reviewerName?.closest('.detail-reviewer-row')?.classList.toggle('hidden', !showReviewer);

    if (this.el.approvalNotes) {
      this.el.approvalNotes.disabled = locked || !hasRoom;
      if (locked && room?.approval?.notes != null) {
        this.el.approvalNotes.value = room.approval.notes;
      }
    }

    const editFold = this.el.editRoomId?.closest('.panel-fold');
    if (editFold) editFold.classList.toggle('hidden', locked || !hasRoom);

    if (locked && room) {
      this.el.approvalMeta?.classList.remove('hidden');
      if (this.el.approvalBy) this.el.approvalBy.textContent = room.approval.approved_by || fi.notDetected;
      if (this.el.approvalDate) {
        this.el.approvalDate.textContent = formatFiDateShort(room.approval.approved_at) || fi.notDetected;
      }
    } else {
      this.el.approvalMeta?.classList.add('hidden');
    }

    if (this.el.detailApproval) {
      this.el.detailApproval.textContent = locked ? fi.approvedLocked : fi.notApproved;
    }
  }

  _setRoomEditEnabled(enabled, room = null) {
    if (this.el.editRoomId) {
      this.el.editRoomId.disabled = !enabled;
      if (room) this.el.editRoomId.value = room.room_id;
    }
    if (this.el.editRoomType) {
      this.el.editRoomType.disabled = !enabled;
      if (room) this.el.editRoomType.value = room.room_type || 'WC';
    }
    if (this.el.btnEditRoom) this.el.btnEditRoom.disabled = !enabled || !room;
    if (this.el.btnDeleteRoom) this.el.btnDeleteRoom.disabled = !enabled || !room;
    if (this.el.btnConvertPolygon) {
      this.el.btnConvertPolygon.disabled = !enabled || !room || hasEditablePolygon(room);
    }
    if (this.el.btnAddVertex) {
      this.el.btnAddVertex.disabled = !enabled || !room || !hasEditablePolygon(room);
    }
    if (this.el.btnRemoveVertex) {
      this.el.btnRemoveVertex.disabled = !enabled || !room || !hasEditablePolygon(room);
    }
    if (this.el.reviewerName) this.el.reviewerName.disabled = !enabled;
    if (this.el.approvalNotes) this.el.approvalNotes.disabled = !enabled;
  }

  renderLockedHint(locked) {
    if (!this.el.lockedHint) return;
    this.el.lockedHint.classList.toggle('hidden', !locked);
    this.el.lockedHint.textContent = fi.lockedHint;
  }

  renderToolStatus(tool) {
    if (!this.el.toolStatus) return;
    this.el.toolStatus.classList.add('hidden');
  }

  setEditingToolsEnabled(hasProject, roomLocked, hasRoom) {
    const canEdit = hasProject && !roomLocked;
    const roomBtns = [
      'btnAddRoom', 'btnEditRoom', 'btnConvertPolygon', 'btnAddVertex',
      'btnRemoveVertex', 'btnDeleteRoom',
    ];
    const fixtureBtns = ['btnAddToilet', 'btnAddSink', 'btnAddUrinal', 'btnDeleteMarker'];
    for (const id of roomBtns) {
      if (this.el[id]) this.el[id].disabled = !canEdit;
    }
    for (const id of fixtureBtns) {
      if (this.el[id]) this.el[id].disabled = !canEdit || !hasRoom;
    }
    if (this.el.btnToolSelect) this.el.btnToolSelect.disabled = !hasProject;
    if (this.el.btnToolPan) this.el.btnToolPan.disabled = !hasProject;
    return canEdit && hasRoom;
  }

  renderHistory(room) {
    const list = this.el.roomHistoryList;
    if (!list) return;
    list.innerHTML = '';
    const entries = visibleHistoryEntries(room);
    if (!entries.length) {
      list.innerHTML = `<li class="history-empty">${fi.noHistory}</li>`;
      return;
    }
    for (const entry of [...entries].reverse()) {
      const meta = historyEntryMeta(entry);
      const li = document.createElement('li');
      li.className = meta.className;

      const badge = document.createElement('span');
      badge.className = 'history-badge';
      badge.textContent = meta.badge;

      const text = document.createElement('span');
      text.className = 'history-text';
      text.textContent = formatHistoryLine(entry);

      li.append(badge, text);
      list.appendChild(li);
    }
  }

  renderSelectedFixture(room, markerId) {
    const block = this.el.selectedFixtureBlock;
    const select = this.el.markerTypeSelect;
    if (!block || !select) return;

    const marker = markerId ? room.markers.find((m) => m.id === markerId) : null;
    if (!marker || isRoomLocked(room)) {
      block.classList.add('hidden');
      return;
    }

    block.classList.remove('hidden');
    select.value = marker.type;
    select.disabled = false;
  }

  renderSales(room) {
    const list = this.el.salesList;
    if (!list) return;
    list.innerHTML = '';
    const items = room.sales_suggestions || [];
    if (!items.length) {
      list.innerHTML = `<p class="sales-list-empty">${fi.noSales}</p>`;
      return;
    }
    for (const item of items) {
      const div = document.createElement('div');
      div.className = 'sales-item';
      const label = document.createElement('span');
      label.className = 'sales-item-label';
      label.textContent = `${item.type} ×${item.count}`;
      div.appendChild(label);
      if (!item.added_to_request) {
        const btn = document.createElement('button');
        btn.className = 'btn btn-secondary btn-sm';
        btn.textContent = fi.addToRequest;
        btn.dataset.type = item.type;
        div.appendChild(btn);
      } else {
        const span = document.createElement('span');
        span.style.color = 'var(--green)';
        span.textContent = fi.added;
        div.appendChild(span);
      }
      list.appendChild(div);
    }
  }

  setActiveTool(tool) {
    for (const [t, id] of Object.entries(TOOL_BUTTONS)) {
      const btn = this.el[id];
      if (!btn) continue;
      btn.classList.toggle('active', t === tool);
    }
    this.renderToolStatus(tool);
  }

  setShowAllButton(active, enabled) {
    const btn = this.el.btnShowAllRooms;
    if (!btn) return;
    btn.disabled = !enabled;
    btn.classList.toggle('active', active);
  }

  setToolbarEnabled(hasProject) {
    if (this.el.btnExportJson) this.el.btnExportJson.disabled = !hasProject;
    if (this.el.btnExportDataset) this.el.btnExportDataset.disabled = !hasProject;
    if (this.el.btnExportPdf) this.el.btnExportPdf.disabled = !hasProject;
    if (this.el.btnExportExcel) this.el.btnExportExcel.disabled = !hasProject;
    if (this.el.btnShowAllRooms) this.el.btnShowAllRooms.disabled = !hasProject;
  }

  setMaaraExportEnabled(project) {
    const enabled = !!project && allRoomsApproved(project);
    if (this.el.btnExportMaara) {
      this.el.btnExportMaara.disabled = !enabled;
      this.el.btnExportMaara.title = enabled ? fi.exportReport : fi.maaraExportBlocked;
    }
    if (this.el.btnExportExcel) {
      this.el.btnExportExcel.disabled = !enabled;
      this.el.btnExportExcel.title = enabled ? fi.exportExcel : fi.maaraExportBlocked;
    }
  }

  setHistoryButtons(canUndo, canRedo) {
    this.el.btnUndo.disabled = !canUndo;
    this.el.btnRedo.disabled = !canRedo;
  }
}

export { syncProjectStatus, countMarkers };
