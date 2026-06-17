import { getTrainingStats } from './api.js';

const els = {
  readinessCard: document.getElementById('readiness-card'),
  readinessLabel: document.getElementById('readiness-label'),
  readinessBadge: document.getElementById('readiness-badge'),
  readinessFill: document.getElementById('readiness-progress-fill'),
  readinessCurrent: document.getElementById('readiness-current'),
  readinessTarget: document.getElementById('readiness-target'),
  readinessPercent: document.getElementById('readiness-percent'),
  readinessReady: document.getElementById('readiness-ready'),
  datasetVersion: document.getElementById('dataset-version'),
  statApproved: document.getElementById('stat-approved'),
  statRejected: document.getElementById('stat-rejected'),
  statExportedApproved: document.getElementById('stat-exported-approved'),
  statExportedRejected: document.getElementById('stat-exported-rejected'),
  statBlueprints: document.getElementById('stat-blueprints'),
  statToilet: document.getElementById('stat-toilet'),
  statSink: document.getElementById('stat-sink'),
  statUrinal: document.getElementById('stat-urinal'),
  statToday: document.getElementById('stat-today'),
  statWeek: document.getElementById('stat-week'),
  statAvgCorrections: document.getElementById('stat-avg-corrections'),
  statAccuracy: document.getElementById('stat-accuracy'),
  roomTypeList: document.getElementById('room-type-list'),
  versionList: document.getElementById('version-list'),
  btnRefresh: document.getElementById('btn-refresh-stats'),
};

const readinessLabelsFI = {
  too_early: 'Liian aikaista',
  early_prototype: 'Varhaisen prototyypin koulutus mahdollinen',
  good: 'Hyvä koulutusdatasetti',
  production: 'Tuotantokoulutusdatasetti',
};

function renderStats(stats) {
  const r = stats.readiness || {};
  els.readinessLabel.textContent = readinessLabelsFI[r.level] || r.label || '—';
  els.readinessBadge.textContent = readinessLabelsFI[r.level] || r.label || '—';
  els.readinessBadge.className = `readiness-badge level-${r.level || 'too_early'}`;
  els.readinessFill.style.width = `${r.progress_percent ?? 0}%`;
  els.readinessCurrent.textContent = r.current_rooms ?? 0;
  els.readinessTarget.textContent = r.target_rooms ?? 500;
  els.readinessPercent.textContent = `${r.progress_percent ?? 0}%`;

  const ready = !!r.ready;
  els.readinessReady.textContent = `Valmis tekoälykoulutukseen: ${ready ? 'KYLLÄ' : 'EI'} (tavoite: ${r.target_rooms ?? 500} huonetta)`;
  els.readinessReady.className = `readiness-ready-line ${ready ? 'ready-yes' : 'ready-no'}`;

  els.datasetVersion.textContent = stats.dataset_version || 'v1';
  els.statApproved.textContent = stats.approved_rooms ?? 0;
  els.statRejected.textContent = stats.rejected_rooms ?? 0;
  els.statExportedApproved.textContent = stats.exported_approved_rooms ?? 0;
  els.statExportedRejected.textContent = stats.exported_rejected_rooms ?? 0;
  els.statBlueprints.textContent = stats.blueprint_count ?? 0;

  const fixtures = stats.fixture_counts || {};
  els.statToilet.textContent = fixtures.toilet ?? 0;
  els.statSink.textContent = fixtures.sink ?? 0;
  els.statUrinal.textContent = fixtures.urinal ?? 0;

  els.statToday.textContent = stats.rooms_reviewed_today ?? 0;
  els.statWeek.textContent = stats.rooms_reviewed_this_week ?? 0;
  els.statAvgCorrections.textContent = (stats.avg_corrections_per_room ?? 0).toFixed(1);
  els.statAccuracy.textContent = `${(stats.detection_accuracy_estimate ?? 0).toFixed(0)}%`;

  const types = stats.top_room_types || [];
  if (!types.length) {
    els.roomTypeList.innerHTML = '<li class="muted">Ei dataa vielä</li>';
  } else {
    els.roomTypeList.innerHTML = types
      .map((t) => `<li><span>${escapeHtml(t.room_type)}</span><strong>${t.count}</strong></li>`)
      .join('');
  }

  const versions = stats.available_versions || [];
  const active = stats.dataset_version || 'v1';
  if (!versions.length) {
    els.versionList.innerHTML = `<li class="active">${escapeHtml(active)} (aktiivinen, tyhjä)</li>`;
  } else {
    els.versionList.innerHTML = versions
      .map((v) => `<li class="${v === active ? 'active' : ''}">${escapeHtml(v)}${v === active ? ' (aktiivinen)' : ''}</li>`)
      .join('');
  }
}

function escapeHtml(s) {
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

async function loadStats() {
  try {
    const stats = await getTrainingStats();
    renderStats(stats);
  } catch (err) {
    els.readinessLabel.textContent = 'Lataus epäonnistui';
    els.readinessReady.textContent = err.message || 'Virhe';
  }
}

els.btnRefresh?.addEventListener('click', loadStats);
loadStats();
