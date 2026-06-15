import {
  allRoomsApproved,
  approvedRooms,
  aggregateSalesSuggestions,
  projectApprovedDate,
  projectFixtureTotals,
  projectProgress,
  projectReviewers,
} from './store.js';
import { formatFiDate, fi } from './i18n.js';

/** @param {import('./store.js').Project} project */
export function buildMaaraluettelo(project) {
  if (!allRoomsApproved(project)) {
    throw new Error(fi.maaraExportBlocked);
  }

  const prog = projectProgress(project);
  const totals = projectFixtureTotals(project, { approvedOnly: true });
  const reviewers = projectReviewers(project);
  const rooms = approvedRooms(project).map((room) => ({
    room_id: room.room_id,
    label: room.label || room.room_id,
    room_type: room.room_type,
    approved_by: room.approval?.approved_by || '',
    approved_at: room.approval?.approved_at || '',
    counts: { ...room.final_counts },
  }));

  return {
    title: 'MÄÄRÄLUETTELO',
    project_name: project.meta.name,
    date: projectApprovedDate(project),
    reviewed_by: reviewers.join(', '),
    summary: {
      total_rooms: prog.total,
      approved_rooms: prog.approved,
      fixtures: totals,
    },
    rooms,
    sales_suggestions: aggregateSalesSuggestions(project, { approvedOnly: true }),
    generated_at: new Date().toISOString(),
  };
}

function slug(name) {
  return (name || 'maaraluettelo').replace(/\s+/g, '-').replace(/[^\w-]/g, '');
}

function downloadBlob(filename, blob) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = filename;
  a.click();
  URL.revokeObjectURL(a.href);
}

/** @param {import('./store.js').Project} project */
export function exportMaaraluetteloJSON(project) {
  const data = buildMaaraluettelo(project);
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
  downloadBlob(`${slug(project.meta.name)}-maaraluettelo.json`, blob);
}

/** @param {import('./store.js').Project} project */
export function exportMaaraluetteloCSV(project) {
  const data = buildMaaraluettelo(project);
  const lines = [
    'Kenttä,Arvo',
    `Projekti,${csvCell(data.project_name)}`,
    `Päivämäärä,${csvCell(formatFiDate(data.date))}`,
    `Tarkistettu,${csvCell(data.reviewed_by)}`,
    `Huoneita yhteensä,${data.summary.total_rooms}`,
    `Hyväksyttyjä huoneita,${data.summary.approved_rooms}`,
    `WC-istuimet,${data.summary.fixtures.toilet}`,
    `Altaat,${data.summary.fixtures.sink}`,
    `Urinaalit,${data.summary.fixtures.urinal}`,
    '',
    'Huone,Tyyppi,WC-istuimet,Altaat,Urinaalit',
  ];

  for (const room of data.rooms) {
    lines.push([
      csvCell(room.label),
      csvCell(room.room_type),
      room.counts.toilet,
      room.counts.sink,
      room.counts.urinal,
    ].join(','));
  }

  if (data.sales_suggestions.length) {
    lines.push('', 'Lisämyyntiehdotus,Tyyppi,Määrä');
    for (const item of data.sales_suggestions) {
      lines.push(['', csvCell(item.type), item.count].join(','));
    }
  }

  const blob = new Blob([lines.join('\n')], { type: 'text/csv;charset=utf-8' });
  downloadBlob(`${slug(project.meta.name)}-maaraluettelo.csv`, blob);
}

function csvCell(value) {
  const s = String(value ?? '');
  if (s.includes(',') || s.includes('"') || s.includes('\n')) {
    return `"${s.replace(/"/g, '""')}"`;
  }
  return s;
}

/** @param {import('./store.js').Project} project */
export function exportMaaraluetteloHTML(project) {
  const data = buildMaaraluettelo(project);
  const html = `<!DOCTYPE html>
<html lang="fi">
<head>
  <meta charset="UTF-8" />
  <title>Määräluettelo — ${escapeHtml(data.project_name)}</title>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 720px; margin: 2rem auto; color: #111; line-height: 1.5; }
    h1 { font-size: 1.5rem; letter-spacing: 0.06em; margin-bottom: 1.5rem; }
    h2 { font-size: 1rem; margin: 1.5rem 0 0.5rem; text-transform: uppercase; letter-spacing: 0.04em; color: #444; }
    dl { display: grid; grid-template-columns: 10rem 1fr; gap: 0.25rem 1rem; margin: 0 0 1rem; }
    dt { color: #555; }
    dd { margin: 0; font-weight: 600; }
    .room { border: 1px solid #ddd; border-radius: 8px; padding: 0.75rem 1rem; margin-bottom: 0.75rem; }
    .room h3 { margin: 0 0 0.35rem; font-size: 1rem; }
    .fixtures { margin: 0.25rem 0 0; padding-left: 1.1rem; }
    .sales { background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 8px; padding: 1rem; }
    .note { font-size: 0.9rem; color: #555; margin-top: 0.75rem; }
    @media print { body { margin: 1rem; } }
  </style>
</head>
<body>
  <h1>${escapeHtml(data.title)}</h1>

  <dl>
    <dt>Projekti</dt><dd>${escapeHtml(data.project_name)}</dd>
    <dt>Päivämäärä</dt><dd>${escapeHtml(formatFiDate(data.date))}</dd>
    <dt>Tarkistettu</dt><dd>${escapeHtml(data.reviewed_by || '—')}</dd>
  </dl>

  <h2>Yhteenveto</h2>
  <dl>
    <dt>Huoneita yhteensä</dt><dd>${data.summary.total_rooms}</dd>
    <dt>Hyväksyttyjä huoneita</dt><dd>${data.summary.approved_rooms}</dd>
  </dl>

  <h2>Kalusteet</h2>
  <dl>
    <dt>WC-istuimet</dt><dd>${data.summary.fixtures.toilet}</dd>
    <dt>Altaat</dt><dd>${data.summary.fixtures.sink}</dd>
    <dt>Urinaalit</dt><dd>${data.summary.fixtures.urinal}</dd>
  </dl>

  <h2>Huonekohtaiset määrät</h2>
  ${data.rooms.map((room) => `
  <div class="room">
    <h3>${escapeHtml(room.label)}</h3>
    <p>Tyyppi: ${escapeHtml(room.room_type)}</p>
    <ul class="fixtures">
      <li>WC-istuimet: ${room.counts.toilet}</li>
      <li>Altaat: ${room.counts.sink}</li>
      <li>Urinaalit: ${room.counts.urinal}</li>
    </ul>
  </div>`).join('')}

  ${data.sales_suggestions.length ? `
  <h2>Lisämyyntiehdotukset</h2>
  <div class="sales">
    <ul>
      ${data.sales_suggestions.map((item) => `<li>${escapeHtml(item.type)}: ${item.count} kpl</li>`).join('')}
    </ul>
    <p class="note">${escapeHtml(fi.maaraSalesNote)}</p>
  </div>` : ''}
</body>
</html>`;

  const blob = new Blob([html], { type: 'text/html;charset=utf-8' });
  downloadBlob(`${slug(project.meta.name)}-maaraluettelo.html`, blob);
}

function escapeHtml(text) {
  return String(text ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

/** @param {import('./store.js').Project} project */
/** @param {'html'|'json'|'csv'} format */
export function exportMaaraluettelo(project, format = 'html') {
  if (format === 'json') exportMaaraluetteloJSON(project);
  else if (format === 'csv') exportMaaraluetteloCSV(project);
  else exportMaaraluetteloHTML(project);
}
