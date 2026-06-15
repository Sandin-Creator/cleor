/** Minimal inline SVG icons for toolbar (monochrome, professional). */

const NS = 'http://www.w3.org/2000/svg';

const ICONS = {
  fit: ['M2 2h4v1.5H4.5V6H3V2zm10 0v4h-1.5V3.5H10V2h4zM2 14v-4h1.5v2.5H6V14H2zm12 0h-4v-1.5h2.5V10H14v4z'],
  layers: ['M1 4l7-2.5L15 4 8 6.5 1 4zm0 4l7 2.5L15 8l-7 2.5L1 8zm0 4l7 2.5L15 12l-7 2.5L1 12z'],
  select: ['M4 2l1.2 2.5L8 5 5.2 5.5 4 8 2.8 5.5 0 5l2.8-.5L4 2zm8 6a3 3 0 110 6 3 3 0 010-6z'],
  pan: ['M8 1.5c.5 0 .9.4.9.9V6h3.6c.5 0 .9.4.9.9v.2c0 .2-.1.5-.3.6L9.8 9.5 11 13c.1.4-.1.8-.5.9h-.2c-.2 0-.4-.1-.5-.3L8.5 10.5 6.7 13.6c-.1.2-.3.3-.5.3h-.2c-.4-.1-.6-.5-.5-.9l1.2-3.5L2.9 7.7c-.2-.1-.3-.4-.3-.6v-.2c0-.5.4-.9.9-.9H7V2.4c0-.5.4-.9.9-.9z'],
  room: ['M2 3h12v10H2V3zm1.5 1.5v7h9v-7h-9z'],
  edit: ['M11.5 2.5l2 2-7.5 7.5H4v-2l7.5-7.5zM3 13h10v1.5H3V13z'],
  polygon: ['M8 1.5L14 5v6l-6 3.5L2 11V5l6-3.5zm0 1.8L3.5 5.5V10l4.5 2.7L12.5 10V5.5L8 3.3z'],
  plus: ['M7.25 3h1.5v4.25H13v1.5H8.75V13h-1.5V8.75H3v-1.5h4.25V3z'],
  minus: ['M3 7.25h10v1.5H3v-1.5z'],
  trash: ['M5.5 3V2h5v1h3v1.5h-1v8c0 .8-.7 1.5-1.5 1.5h-7c-.8 0-1.5-.7-1.5-1.5v-8h-1V3h3zm1.5 2v6h1.5V5H7zm3 0v6h1.5V5h-1.5z'],
  undo: ['M3 4.5V2L0 5.5 3 9V6.5c0 2.2 1.8 4 4 4 1.5 0 2.8-.8 3.5-2h-1.8c-.5.8-1.4 1.3-2.4 1.3-1.7 0-3-1.3-3-3z'],
  redo: ['M13 4.5V2l3 3.5-3 3.5V6.5c0 2.2-1.8 4-4 4-1.5 0-2.8-.8-3.5-2h1.8c.5.8 1.4 1.3 2.4 1.3 1.7 0 3-1.3 3-3z'],
  close: ['M3.5 3L8 7.5 12.5 3 14 4.5 9.5 9 14 13.5 12.5 15 8 10.5 3.5 15 2 13.5 6.5 9 2 4.5 3.5 3z'],
};

export function svgIcon(name, { size = 13, className = 'tool-svg' } = {}) {
  const el = document.createElementNS(NS, 'svg');
  el.setAttribute('width', String(size));
  el.setAttribute('height', String(size));
  el.setAttribute('viewBox', '0 0 16 16');
  el.setAttribute('aria-hidden', 'true');
  if (className) el.setAttribute('class', className);
  for (const d of ICONS[name] || []) {
    const p = document.createElementNS(NS, 'path');
    p.setAttribute('d', d);
    p.setAttribute('fill', 'currentColor');
    el.appendChild(p);
  }
  return el;
}

export function mountToolbarIcons() {
  document.querySelectorAll('.tool-chip[data-icon]').forEach((btn) => {
    if (btn.dataset.iconMounted) return;
    const icon = svgIcon(btn.dataset.icon);
    btn.prepend(icon);
    btn.dataset.iconMounted = '1';
  });
}
