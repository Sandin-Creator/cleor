import { getRoomBounds, roomShapeStatus } from './store.js';
import { roomLabelPos } from './markers.js';

const MAX_ZOOM_AUTO_FIT = 2.5;
const MIN_ZOOM = 0.05;
const MAX_ZOOM = 8;
const HANDLE_R = 7;

export class BlueprintView {
  constructor(viewport, wrap, img, svg) {
    this.viewport = viewport;
    this.wrap = wrap;
    this.img = img;
    this.svg = svg;
    this.scale = 1;
    this.tx = 0;
    this.ty = 0;
    this.panning = false;
    this.panStart = { x: 0, y: 0, tx: 0, ty: 0 };
    this.tool = 'select';
    this.dragging = false;
    this.dragMode = null;
    this.dragMarkerId = null;
    this.dragEl = null;
    this._dragMove = null;
    this._dragUp = null;
    this._dragStart = null;
    this.onImageClick = null;
    this.onMarkerDrag = null;
    this.onMarkerDelete = null;
    this.onMarkerSelect = null;
    this.onRoomSelect = null;
    this.onRoomLabelDrag = null;
    this.onRoomBBoxChange = null;
    this.onPolygonChange = null;
    this.onPolygonAddVertex = null;
    this.onPolygonRemoveVertex = null;
    this.onAddRoom = null;
    this.showAllRooms = false;
    this.selectedRoomId = null;
    this.selectedVertexIndex = null;
    this.canEditRoom = true;
    this._bind();
  }

  get isDragging() {
    return this.dragging;
  }

  _bind() {
    this.viewport.addEventListener('wheel', (e) => this._onWheel(e), { passive: false });
    this.viewport.addEventListener('pointerdown', (e) => this._onPointerDown(e));
    window.addEventListener('pointermove', (e) => this._onPointerMove(e));
    window.addEventListener('pointerup', (e) => this._onPointerUp(e));
    this.viewport.addEventListener('dblclick', () => this.fit());
  }

  loadImage(url) {
    return new Promise((resolve, reject) => {
      this.img.onload = () => {
        this.svg.setAttribute('width', String(this.img.naturalWidth));
        this.svg.setAttribute('height', String(this.img.naturalHeight));
        resolve();
      };
      this.img.onerror = reject;
      this.img.src = url;
    });
  }

  _mouseInViewport(clientX, clientY) {
    const rect = this.viewport.getBoundingClientRect();
    return { x: clientX - rect.left, y: clientY - rect.top };
  }

  screenToImage(clientX, clientY) {
    const { x: mx, y: my } = this._mouseInViewport(clientX, clientY);
    return {
      x: Math.round((mx - this.tx) / this.scale),
      y: Math.round((my - this.ty) / this.scale),
    };
  }

  fit() {
    const vw = this.viewport.clientWidth;
    const vh = this.viewport.clientHeight;
    const iw = this.img.naturalWidth;
    const ih = this.img.naturalHeight;
    if (!iw || !ih) return;
    this.scale = Math.min(vw / iw, vh / ih) * 0.95;
    this.tx = (vw - iw * this.scale) / 2;
    this.ty = (vh - ih * this.scale) / 2;
    this._apply();
  }

  roomFitPadding(bounds) {
    return Math.max(250, Math.max(bounds.width, bounds.height) * 0.75);
  }

  fitBounds(bounds, padding, opts = {}) {
    const maxZoom = opts.maxZoom ?? MAX_ZOOM_AUTO_FIT;
    const vw = this.viewport.clientWidth;
    const vh = this.viewport.clientHeight;
    const iw = this.img.naturalWidth;
    const ih = this.img.naturalHeight;
    if (!iw || !ih || !bounds || bounds.width <= 0 || bounds.height <= 0) {
      this.fit();
      return;
    }

    const pad = padding ?? this.roomFitPadding(bounds);
    const bx = Math.max(0, bounds.x - pad);
    const by = Math.max(0, bounds.y - pad);
    const bw = Math.min(iw - bx, bounds.width + pad * 2);
    const bh = Math.min(ih - by, bounds.height + pad * 2);

    let scale = Math.min(vw / bw, vh / bh) * 0.92;
    const fitAllScale = Math.min(vw / iw, vh / ih) * 0.95;
    scale = Math.min(scale, maxZoom * fitAllScale);

    const cx = bx + bw / 2;
    const cy = by + bh / 2;
    this.scale = scale;
    this.tx = vw / 2 - cx * this.scale;
    this.ty = vh / 2 - cy * this.scale;
    this._apply();
  }

  fitToRoom(room) {
    const markerPad = Math.max(12, Math.min(22, this.img.naturalWidth / 400));
    const bounds = getRoomBounds(room, markerPad);
    if (bounds) this.fitBounds(bounds, this.roomFitPadding(bounds));
    else this.fit();
  }

  zoomAtPoint(mx, my, factor) {
    const imageX = (mx - this.tx) / this.scale;
    const imageY = (my - this.ty) / this.scale;
    const newScale = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, this.scale * factor));
    this.tx = mx - imageX * newScale;
    this.ty = my - imageY * newScale;
    this.scale = newScale;
    this._apply();
  }

  zoomIn() {
    const vw = this.viewport.clientWidth;
    const vh = this.viewport.clientHeight;
    this.zoomAtPoint(vw / 2, vh / 2, 1.1);
  }

  zoomOut() {
    const vw = this.viewport.clientWidth;
    const vh = this.viewport.clientHeight;
    this.zoomAtPoint(vw / 2, vh / 2, 0.9);
  }

  _apply() {
    this.wrap.style.transform = `translate(${this.tx}px, ${this.ty}px) scale(${this.scale})`;
  }

  _wheelDelta(e) {
    let delta = e.deltaY;
    if (e.deltaMode === 1) delta *= 16;
    else if (e.deltaMode === 2) delta *= this.viewport.clientHeight || 400;
    return delta;
  }

  _onWheel(e) {
    e.preventDefault();
    e.stopPropagation();
    const { x: mx, y: my } = this._mouseInViewport(e.clientX, e.clientY);
    const delta = this._wheelDelta(e);
    let factor;
    if (e.ctrlKey) factor = Math.exp(-delta * 0.01);
    else if (Math.abs(delta) < 50) factor = Math.exp(-delta * 0.002);
    else factor = delta < 0 ? 1.1 : 0.9;
    this.zoomAtPoint(mx, my, factor);
  }

  _onPointerDown(e) {
    if (e.button !== 0 || this.dragging) return;
    if (e.target.closest?.('.marker, .room-label-pin, .bbox-handle, .bbox-move, .poly-handle, .polygon-move, .poly-edge-hit')) return;

    if (this.tool === 'add-room') {
      const pt = this.screenToImage(e.clientX, e.clientY);
      this.onAddRoom?.(pt.x, pt.y);
      return;
    }

    if (this.tool.startsWith('add-') && this.tool !== 'add-room' && this.tool !== 'add-vertex') {
      const pt = this.screenToImage(e.clientX, e.clientY);
      this.onImageClick?.(pt.x, pt.y, this.tool.slice(4));
      return;
    }

    if (this.tool === 'add-vertex') {
      const pt = this.screenToImage(e.clientX, e.clientY);
      if (e.target.classList?.contains('poly-edge-hit')) {
        const roomId = e.target.closest('[data-room-id]')?.dataset.roomId;
        if (roomId) this.onPolygonAddVertex?.(roomId, pt.x, pt.y);
        return;
      }
      this._tryAddVertexAt(pt.x, pt.y);
      return;
    }

    if (this.tool === 'pan') {
      this.panning = true;
      this.viewport.classList.add('panning');
      this.panStart = { x: e.clientX, y: e.clientY, tx: this.tx, ty: this.ty };
      return;
    }

    if (this.tool === 'select') {
      this.onMarkerSelect?.(null, { deferRefresh: true });
      this.updateMarkerSelection(null);
    }
  }

  _onPointerMove(e) {
    if (this.dragging) return;
    if (!this.panning) return;
    this.tx = this.panStart.tx + (e.clientX - this.panStart.x);
    this.ty = this.panStart.ty + (e.clientY - this.panStart.y);
    this._apply();
  }

  _onPointerUp() {
    if (this.panning) {
      this.panning = false;
      this.viewport.classList.remove('panning');
    }
  }

  setTool(tool) {
    this.tool = tool || 'select';
    this.viewport.classList.remove(
      'tool-select', 'tool-pan', 'tool-add', 'tool-delete', 'tool-room',
      'tool-edit-room', 'tool-add-vertex', 'tool-remove-vertex',
    );
    if (this.tool === 'pan') this.viewport.classList.add('tool-pan');
    else if (this.tool === 'edit-room') this.viewport.classList.add('tool-edit-room');
    else if (this.tool === 'add-vertex') this.viewport.classList.add('tool-add-vertex');
    else if (this.tool === 'remove-vertex') this.viewport.classList.add('tool-remove-vertex');
    else if (this.tool === 'add-room') this.viewport.classList.add('tool-room');
    else if (this.tool.startsWith('add-')) this.viewport.classList.add('tool-add');
    else if (this.tool === 'delete') this.viewport.classList.add('tool-delete');
    else this.viewport.classList.add('tool-select');
  }

  _distToSegment(px, py, x1, y1, x2, y2) {
    const dx = x2 - x1;
    const dy = y2 - y1;
    const lenSq = dx * dx + dy * dy;
    if (lenSq === 0) return Math.hypot(px - x1, py - y1);
    let t = ((px - x1) * dx + (py - y1) * dy) / lenSq;
    t = Math.max(0, Math.min(1, t));
    const cx = x1 + t * dx;
    const cy = y1 + t * dy;
    return { dist: Math.hypot(px - cx, py - cy), x: cx, y: cy };
  }

  _tryAddVertexAt(x, y) {
    const room = this._selectedRoom();
    if (!room?.polygon || room.polygon.length < 3) return;
    const pts = this._polygonPoints(room);
    let best = { dist: Infinity, x, y };
    for (let i = 0; i < pts.length; i++) {
      const j = (i + 1) % pts.length;
      const hit = this._distToSegment(x, y, pts[i][0], pts[i][1], pts[j][0], pts[j][1]);
      if (hit.dist < best.dist) best = hit;
    }
    if (best.dist < 40) this.onPolygonAddVertex?.(room.room_id, Math.round(best.x), Math.round(best.y));
  }

  _selectedRoom() {
    return this._rooms?.find((r) => r.room_id === this.selectedRoomId) ?? null;
  }

  _appendRoomShape(layer, room, selected, ns) {
    const status = roomShapeStatus(room);
    const opacity = selected ? '1' : '0.55';

    if (room.polygon?.length >= 3) {
      const points = room.polygon
        .map((p) => {
          const x = Array.isArray(p) ? p[0] : p.x;
          const y = Array.isArray(p) ? p[1] : p.y;
          return `${x},${y}`;
        })
        .join(' ');
      const poly = document.createElementNS(ns, 'polygon');
      poly.setAttribute('class', `room-shape ${status}`);
      poly.setAttribute('points', points);
      poly.setAttribute('opacity', opacity);
      layer.appendChild(poly);
      return;
    }

    const [x, y, w, h] = room.bbox || [0, 0, 0, 0];
    if (w <= 0 || h <= 0) return;
    const rect = document.createElementNS(ns, 'rect');
    rect.setAttribute('class', `room-shape ${status}`);
    rect.setAttribute('x', String(x));
    rect.setAttribute('y', String(y));
    rect.setAttribute('width', String(w));
    rect.setAttribute('height', String(h));
    rect.setAttribute('rx', '3');
    rect.setAttribute('opacity', opacity);
    layer.appendChild(rect);
  }

  _appendRoomLabel(layer, room, selected, ns, canEdit) {
    const pos = roomLabelPos(room);
    const g = document.createElementNS(ns, 'g');
    g.setAttribute('class', `room-label-pin${selected ? ' selected' : ''}`);
    g.dataset.roomId = room.room_id;

    const hit = document.createElementNS(ns, 'circle');
    hit.setAttribute('class', 'room-label-hit');
    hit.setAttribute('cx', String(pos.x));
    hit.setAttribute('cy', String(pos.y));
    hit.setAttribute('r', String(selected ? 16 : 12));

    const body = document.createElementNS(ns, 'circle');
    body.setAttribute('class', 'room-label-body');
    body.setAttribute('cx', String(pos.x));
    body.setAttribute('cy', String(pos.y));
    body.setAttribute('r', String(selected ? 11 : 8));

    const text = document.createElementNS(ns, 'text');
    text.setAttribute('class', 'room-label-text');
    text.setAttribute('x', String(pos.x));
    text.setAttribute('y', String(pos.y + 4));
    text.setAttribute('text-anchor', 'middle');
    text.setAttribute('pointer-events', 'none');
    const shortId = room.room_id.length > 8 ? room.room_id.slice(0, 7) + '…' : room.room_id;
    text.textContent = shortId;

    g.append(hit, body, text);
    if (canEdit) this._bindRoomLabel(g, room);
    else {
      g.addEventListener('pointerdown', (e) => {
        e.stopPropagation();
        this.onRoomSelect?.(room.room_id);
      });
    }
    layer.appendChild(g);
  }

  _appendBBoxEditor(layer, room, ns) {
    const [x, y, w, h] = room.bbox || [0, 0, 0, 0];
    if (w <= 0 || h <= 0) return;

    const g = document.createElementNS(ns, 'g');
    g.setAttribute('class', 'room-bbox-editor');
    g.dataset.roomId = room.room_id;

    const move = document.createElementNS(ns, 'rect');
    move.setAttribute('class', 'bbox-move');
    move.setAttribute('x', String(x));
    move.setAttribute('y', String(y));
    move.setAttribute('width', String(w));
    move.setAttribute('height', String(h));
    move.setAttribute('rx', '3');
    g.appendChild(move);

    const corners = {
      nw: [x, y],
      ne: [x + w, y],
      se: [x + w, y + h],
      sw: [x, y + h],
      n: [x + w / 2, y],
      s: [x + w / 2, y + h],
      e: [x + w, y + h / 2],
      w: [x, y + h / 2],
    };
    for (const [corner, [cx, cy]] of Object.entries(corners)) {
      const handle = document.createElementNS(ns, 'circle');
      handle.setAttribute('class', `bbox-handle bbox-${corner}`);
      handle.setAttribute('cx', String(cx));
      handle.setAttribute('cy', String(cy));
      handle.setAttribute('r', String(HANDLE_R));
      handle.dataset.corner = corner;
      g.appendChild(handle);
    }

    this._bindBBoxEditor(g, room);
    layer.appendChild(g);
  }

  _appendPolygonEdgeHits(layer, room, ns) {
    const pts = this._polygonPoints(room);
    if (pts.length < 3) return;

    const g = document.createElementNS(ns, 'g');
    g.dataset.roomId = room.room_id;

    for (let i = 0; i < pts.length; i++) {
      const j = (i + 1) % pts.length;
      const line = document.createElementNS(ns, 'line');
      line.setAttribute('class', 'poly-edge-hit');
      line.setAttribute('x1', String(pts[i][0]));
      line.setAttribute('y1', String(pts[i][1]));
      line.setAttribute('x2', String(pts[j][0]));
      line.setAttribute('y2', String(pts[j][1]));
      g.appendChild(line);
    }
    layer.appendChild(g);
  }

  _appendPolygonVertexHandles(layer, room, ns, { removable = false } = {}) {
    const pts = this._polygonPoints(room);
    if (pts.length < 3) return;

    const g = document.createElementNS(ns, 'g');
    g.setAttribute('class', 'room-polygon-vertices');
    g.dataset.roomId = room.room_id;

    const pointsStr = pts.map((p) => `${p[0]},${p[1]}`).join(' ');
    const outline = document.createElementNS(ns, 'polyline');
    outline.setAttribute('class', 'polygon-edit-outline');
    outline.setAttribute('points', `${pointsStr} ${pts[0][0]},${pts[0][1]}`);
    outline.setAttribute('pointer-events', 'none');
    g.appendChild(outline);

    pts.forEach((p, i) => {
      const handle = document.createElementNS(ns, 'circle');
      handle.setAttribute('class', `poly-handle poly-v${i}${removable ? ' poly-remove' : ''}`);
      handle.setAttribute('cx', String(p[0]));
      handle.setAttribute('cy', String(p[1]));
      handle.setAttribute('r', String(HANDLE_R));
      handle.dataset.index = String(i);
      g.appendChild(handle);
    });

    if (removable) {
      g.addEventListener('pointerdown', (e) => {
        const target = e.target;
        if (!target.classList.contains('poly-handle') || this.tool !== 'remove-vertex') return;
        e.stopPropagation();
        e.preventDefault();
        const idx = Number(target.dataset.index);
        if (!Number.isNaN(idx)) {
          this.selectedVertexIndex = idx;
          this.onPolygonRemoveVertex?.(room.room_id, idx);
        }
      });
    }
    layer.appendChild(g);
  }

  _polygonPoints(room) {
    return (room.polygon || []).map((p) => {
      const x = Array.isArray(p) ? p[0] : p.x;
      const y = Array.isArray(p) ? p[1] : p.y;
      return [x, y];
    });
  }

  _appendPolygonEditor(layer, room, ns) {
    const pts = this._polygonPoints(room);
    if (pts.length < 3) return;

    const g = document.createElementNS(ns, 'g');
    g.setAttribute('class', 'room-polygon-editor');
    g.dataset.roomId = room.room_id;

    const pointsStr = pts.map((p) => `${p[0]},${p[1]}`).join(' ');
    const hit = document.createElementNS(ns, 'polygon');
    hit.setAttribute('class', 'polygon-move');
    hit.setAttribute('points', pointsStr);
    g.appendChild(hit);

    const outline = document.createElementNS(ns, 'polyline');
    outline.setAttribute('class', 'polygon-edit-outline');
    outline.setAttribute('points', `${pointsStr} ${pts[0][0]},${pts[0][1]}`);
    outline.setAttribute('pointer-events', 'none');
    g.appendChild(outline);

    pts.forEach((p, i) => {
      const handle = document.createElementNS(ns, 'circle');
      handle.setAttribute('class', `poly-handle poly-v${i}`);
      handle.setAttribute('cx', String(p[0]));
      handle.setAttribute('cy', String(p[1]));
      handle.setAttribute('r', String(HANDLE_R));
      handle.dataset.index = String(i);
      g.appendChild(handle);
    });

    this._bindPolygonEditor(g, room);
    layer.appendChild(g);
  }

  _updatePolygonEditor(g, polygon) {
    const pts = polygon.map((p) => [p[0], p[1]]);
    const pointsStr = pts.map((p) => `${p[0]},${p[1]}`).join(' ');
    const hit = g.querySelector('.polygon-move');
    if (hit) hit.setAttribute('points', pointsStr);
    const outline = g.querySelector('.polygon-edit-outline');
    if (outline) outline.setAttribute('points', `${pointsStr} ${pts[0][0]},${pts[0][1]}`);
    pts.forEach((p, i) => {
      const handle = g.querySelector(`.poly-v${i}`);
      if (handle) {
        handle.setAttribute('cx', String(p[0]));
        handle.setAttribute('cy', String(p[1]));
      }
    });
  }

  _bindPolygonEditor(g, room) {
    g.addEventListener('pointerdown', (e) => {
      const target = e.target;
      if (!target.classList.contains('poly-handle') && !target.classList.contains('polygon-move')) return;
      e.stopPropagation();
      e.preventDefault();
      if (!this.canEditRoom || this.tool !== 'edit-room') return;

      const startPt = this.screenToImage(e.clientX, e.clientY);
      const startPoly = this._polygonPoints(room).map((p) => [...p]);
      const vertexIdx = target.dataset.index != null ? Number(target.dataset.index) : null;
      const isMove = target.classList.contains('polygon-move');

      if (vertexIdx != null) this.selectedVertexIndex = vertexIdx;

      this._startDrag(isMove ? 'poly-move' : 'poly-vertex', g, (ev) => {
        const pt = this.screenToImage(ev.clientX, ev.clientY);
        const dx = pt.x - startPt.x;
        const dy = pt.y - startPt.y;
        let next = startPoly.map((p) => [...p]);
        if (isMove) {
          next = next.map((p) => [p[0] + dx, p[1] + dy]);
        } else if (vertexIdx != null) {
          next[vertexIdx] = [startPoly[vertexIdx][0] + dx, startPoly[vertexIdx][1] + dy];
        }
        this._updatePolygonEditor(g, next);
      }, (ev) => {
        const pt = this.screenToImage(ev.clientX, ev.clientY);
        const dx = pt.x - startPt.x;
        const dy = pt.y - startPt.y;
        let next = startPoly.map((p) => [...p]);
        if (isMove) {
          next = next.map((p) => [p[0] + dx, p[1] + dy]);
        } else if (vertexIdx != null) {
          next[vertexIdx] = [startPoly[vertexIdx][0] + dx, startPoly[vertexIdx][1] + dy];
        }
        this.onPolygonChange?.(room.room_id, next, true, isMove);
      });
    });

    g.addEventListener('dblclick', (e) => {
      if (!this.canEditRoom || this.tool !== 'edit-room') return;
      e.stopPropagation();
      const pt = this.screenToImage(e.clientX, e.clientY);
      this.onPolygonAddVertex?.(room.room_id, pt.x, pt.y);
    });
  }

  _updateBBoxEditor(g, bbox) {
    const [x, y, w, h] = bbox;
    const move = g.querySelector('.bbox-move');
    if (move) {
      move.setAttribute('x', String(x));
      move.setAttribute('y', String(y));
      move.setAttribute('width', String(w));
      move.setAttribute('height', String(h));
    }
    const corners = {
      nw: [x, y],
      ne: [x + w, y],
      se: [x + w, y + h],
      sw: [x, y + h],
      n: [x + w / 2, y],
      s: [x + w / 2, y + h],
      e: [x + w, y + h / 2],
      w: [x, y + h / 2],
    };
    for (const [corner, [cx, cy]] of Object.entries(corners)) {
      const handle = g.querySelector(`.bbox-${corner}`);
      if (handle) {
        handle.setAttribute('cx', String(cx));
        handle.setAttribute('cy', String(cy));
      }
    }
  }

  _updateRoomLabelPin(g, x, y) {
    for (const el of g.querySelectorAll('circle')) {
      el.setAttribute('cx', String(x));
      el.setAttribute('cy', String(y));
    }
    const text = g.querySelector('.room-label-text');
    if (text) {
      text.setAttribute('x', String(x));
      text.setAttribute('y', String(y + 4));
    }
  }

  _bindRoomLabel(g, room) {
    g.addEventListener('pointerdown', (e) => {
      e.stopPropagation();
      e.preventDefault();
      if (this.tool === 'delete') return;
      this.onRoomSelect?.(room.room_id);
      if (!this.canEditRoom || this.tool !== 'edit-room') return;

      const start = this.screenToImage(e.clientX, e.clientY);
      const labelStart = roomLabelPos(room);
      this._startDrag('room-label', g, (ev) => {
        const pt = this.screenToImage(ev.clientX, ev.clientY);
        const nx = labelStart.x + (pt.x - start.x);
        const ny = labelStart.y + (pt.y - start.y);
        this._updateRoomLabelPin(g, nx, ny);
        this.onRoomLabelDrag?.(room.room_id, nx, ny, false);
      }, (ev) => {
        const pt = this.screenToImage(ev.clientX, ev.clientY);
        const nx = labelStart.x + (pt.x - start.x);
        const ny = labelStart.y + (pt.y - start.y);
        this.onRoomLabelDrag?.(room.room_id, nx, ny, true);
      });
    });
  }

  _bindBBoxEditor(g, room) {
    g.addEventListener('pointerdown', (e) => {
      const target = e.target;
      if (!target.classList.contains('bbox-handle') && !target.classList.contains('bbox-move')) return;
      e.stopPropagation();
      e.preventDefault();
      if (!this.canEditRoom || this.tool !== 'edit-room') return;

      const corner = target.dataset.corner || null;
      const mode = corner ? `bbox-resize-${corner}` : 'bbox-move';
      const startPt = this.screenToImage(e.clientX, e.clientY);
      const startBBox = [...room.bbox];

      this._startDrag(mode, g, (ev) => {
        const pt = this.screenToImage(ev.clientX, ev.clientY);
        const dx = pt.x - startPt.x;
        const dy = pt.y - startPt.y;
        const bbox = this._resizeBBox(startBBox, corner, dx, dy);
        this._updateBBoxEditor(g, bbox);
      }, (ev) => {
        const pt = this.screenToImage(ev.clientX, ev.clientY);
        const dx = pt.x - startPt.x;
        const dy = pt.y - startPt.y;
        const bbox = this._resizeBBox(startBBox, corner, dx, dy);
        this.onRoomBBoxChange?.(room.room_id, bbox, true, mode === 'bbox-move');
      });
    });
  }

  _resizeBBox(startBBox, corner, dx, dy) {
    let [x, y, w, h] = startBBox;
    if (!corner) {
      x += dx;
      y += dy;
    } else if (corner === 'se') {
      w = Math.max(80, startBBox[2] + dx);
      h = Math.max(60, startBBox[3] + dy);
    } else if (corner === 'sw') {
      x = startBBox[0] + dx;
      w = Math.max(80, startBBox[2] - dx);
      h = Math.max(60, startBBox[3] + dy);
    } else if (corner === 'ne') {
      y = startBBox[1] + dy;
      w = Math.max(80, startBBox[2] + dx);
      h = Math.max(60, startBBox[3] - dy);
    } else if (corner === 'nw') {
      x = startBBox[0] + dx;
      y = startBBox[1] + dy;
      w = Math.max(80, startBBox[2] - dx);
      h = Math.max(60, startBBox[3] - dy);
    } else if (corner === 'n') {
      y = startBBox[1] + dy;
      h = Math.max(60, startBBox[3] - dy);
    } else if (corner === 's') {
      h = Math.max(60, startBBox[3] + dy);
    } else if (corner === 'e') {
      w = Math.max(80, startBBox[2] + dx);
    } else if (corner === 'w') {
      x = startBBox[0] + dx;
      w = Math.max(80, startBBox[2] - dx);
    }
    return [Math.round(x), Math.round(y), Math.round(w), Math.round(h)];
  }

  _startDrag(mode, el, onMove, onUp) {
    this.dragging = true;
    this.dragMode = mode;
    this.dragEl = el;
    el.classList.add('dragging');
    this.viewport.classList.add('dragging-marker');

    this._dragMove = (ev) => onMove(ev);
    this._dragUp = (ev) => {
      window.removeEventListener('pointermove', this._dragMove);
      window.removeEventListener('pointerup', this._dragUp);
      this._dragMove = null;
      this._dragUp = null;
      const mode = this.dragMode;
      this.dragging = false;
      el.classList.remove('dragging');
      this.viewport.classList.remove('dragging-marker');
      onUp(ev);
      this.dragMode = null;
      this.dragEl = null;
      this._lastDragMode = mode;
    };

    window.addEventListener('pointermove', this._dragMove);
    window.addEventListener('pointerup', this._dragUp);
  }

  render(rooms, selectedRoomId, selectedMarkerId, canEditRoom = true, showAllRooms = false) {
    if (this.dragging) return;
    this.canEditRoom = canEditRoom;
    this.showAllRooms = showAllRooms;
    this.selectedRoomId = selectedRoomId;
    this._rooms = rooms;

    while (this.svg.firstChild) this.svg.removeChild(this.svg.firstChild);
    const ns = 'http://www.w3.org/2000/svg';

    const layerRooms = document.createElementNS(ns, 'g');
    layerRooms.setAttribute('id', 'layer-rooms');
    layerRooms.setAttribute('pointer-events', 'none');

    const layerLabels = document.createElementNS(ns, 'g');
    layerLabels.setAttribute('id', 'layer-room-labels');

    const layerEdit = document.createElementNS(ns, 'g');
    layerEdit.setAttribute('id', 'layer-room-edit');

    const layerMarkers = document.createElementNS(ns, 'g');
    layerMarkers.setAttribute('id', 'layer-markers');

    const visibleRooms = showAllRooms
      ? rooms
      : rooms.filter((r) => r.room_id === selectedRoomId);

    for (const room of visibleRooms) {
      const selected = room.room_id === selectedRoomId;
      this._appendRoomShape(layerRooms, room, selected, ns);
      const showLabel = showAllRooms || selected;
      if (showLabel) {
        const labelEditable = canEditRoom && selected && !room.approval?.approved && this.tool === 'edit-room';
        this._appendRoomLabel(layerLabels, room, selected, ns, labelEditable);
      }
      if (selected && canEditRoom && !room.approval?.approved) {
        if (this.tool === 'edit-room') {
          if (room.polygon?.length >= 3) {
            this._appendPolygonEditor(layerEdit, room, ns);
          } else {
            this._appendBBoxEditor(layerEdit, room, ns);
          }
        } else if (this.tool === 'add-vertex' && room.polygon?.length >= 3) {
          this._appendPolygonEdgeHits(layerEdit, room, ns);
          this._appendPolygonVertexHandles(layerEdit, room, ns);
        } else if (this.tool === 'remove-vertex' && room.polygon?.length >= 3) {
          this._appendPolygonVertexHandles(layerEdit, room, ns, { removable: true });
        }
      }
    }

    const markerRooms = showAllRooms ? rooms : rooms.filter((r) => r.room_id === selectedRoomId);
    const radius = Math.max(12, Math.min(22, this.img.naturalWidth / 400));
    const labelFor = { toilet: 'T', sink: 'S', urinal: 'U' };

    for (const room of markerRooms) {
      const isSelected = room.room_id === selectedRoomId;
      for (const m of room.markers || []) {
        const selected = isSelected && m.id === selectedMarkerId;
        const g = document.createElementNS(ns, 'g');
        g.setAttribute('class', `marker ${m.type}${selected ? ' selected' : ''}`);
        g.dataset.id = m.id;

        const hit = document.createElementNS(ns, 'circle');
        hit.setAttribute('class', 'marker-hit');
        hit.setAttribute('cx', String(m.x));
        hit.setAttribute('cy', String(m.y));
        hit.setAttribute('r', String(radius + 8));

        const circle = document.createElementNS(ns, 'circle');
        circle.setAttribute('class', 'marker-body');
        circle.setAttribute('cx', String(m.x));
        circle.setAttribute('cy', String(m.y));
        circle.setAttribute('r', String(radius));

        g.appendChild(hit);
        g.appendChild(circle);

        if (selected) {
          const label = document.createElementNS(ns, 'text');
          label.setAttribute('class', 'marker-label');
          label.setAttribute('x', String(m.x));
          label.setAttribute('y', String(m.y));
          label.setAttribute('pointer-events', 'none');
          label.textContent = labelFor[m.type] || '?';
          g.appendChild(label);
        }

        if (canEditRoom && isSelected && !room.approval?.approved && (this.tool === 'select' || this.tool === 'delete')) {
          this._bindMarker(g, m, radius);
        }
        layerMarkers.appendChild(g);
      }
    }

    this.svg.appendChild(layerRooms);
    this.svg.appendChild(layerEdit);
    this.svg.appendChild(layerLabels);
    this.svg.appendChild(layerMarkers);
  }

  _setMarkerPosition(g, x, y) {
    for (const el of g.querySelectorAll('circle')) {
      el.setAttribute('cx', String(x));
      el.setAttribute('cy', String(y));
    }
    const label = g.querySelector('.marker-label');
    if (label) {
      label.setAttribute('x', String(x));
      label.setAttribute('y', String(y));
    }
  }

  _bindMarker(g, marker, radius) {
    g.addEventListener('pointerdown', (e) => {
      e.stopPropagation();
      e.preventDefault();

      if (this.tool === 'delete') {
        this.onMarkerDelete?.(marker.id);
        return;
      }
      if (this.tool !== 'select') return;

      this.onMarkerSelect?.(marker.id, { deferRefresh: true });
      this.updateMarkerSelection(marker.id);

      const start = this.screenToImage(e.clientX, e.clientY);
      const markerStart = { x: marker.x, y: marker.y };

      this._startDrag('marker', g, (ev) => {
        const pt = this.screenToImage(ev.clientX, ev.clientY);
        const nx = markerStart.x + (pt.x - start.x);
        const ny = markerStart.y + (pt.y - start.y);
        this._setMarkerPosition(g, nx, ny);
        this.onMarkerDrag?.(marker.id, nx, ny, false);
      }, (ev) => {
        const pt = this.screenToImage(ev.clientX, ev.clientY);
        const nx = markerStart.x + (pt.x - start.x);
        const ny = markerStart.y + (pt.y - start.y);
        this.onMarkerDrag?.(marker.id, nx, ny, true);
      });
    });
  }

  updateMarkerSelection(selectedMarkerId) {
    const labelFor = { toilet: 'T', sink: 'S', urinal: 'U' };
    this.svg.querySelectorAll('.marker').forEach((g) => {
      const id = g.dataset.id;
      const selected = id === selectedMarkerId;
      g.classList.toggle('selected', selected);

      let label = g.querySelector('.marker-label');
      if (selected) {
        if (!label) {
          label = document.createElementNS('http://www.w3.org/2000/svg', 'text');
          label.setAttribute('class', 'marker-label');
          label.setAttribute('pointer-events', 'none');
          g.appendChild(label);
        }
        const cx = g.querySelector('.marker-body')?.getAttribute('cx') || '0';
        const cy = g.querySelector('.marker-body')?.getAttribute('cy') || '0';
        label.setAttribute('x', cx);
        label.setAttribute('y', cy);
        const type = [...g.classList].find((c) => ['toilet', 'sink', 'urinal'].includes(c)) || 'toilet';
        label.textContent = labelFor[type] || '?';
      } else if (label) {
        label.remove();
      }
    });
  }
}
