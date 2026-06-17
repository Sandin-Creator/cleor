import * as api from './api.js';
import { ProcessingUI } from './processing.js';

/** Resolve clean blueprint path for review canvas (never annotated export). */
export function cleanBlueprintPath(rec) {
  if (rec.blueprint_image) return rec.blueprint_image;
  const orig = (rec.original_file || '').toLowerCase();
  if (/\.(png|jpe?g|webp)$/.test(orig)) return rec.original_file;
  return 'original/blueprint.png';
}

export class ProjectManager {
  constructor(els, callbacks) {
    this.els = els;
    this.cb = callbacks;
    this.currentId = null;
    this.pollTimer = null;
    this.processing = new ProcessingUI(els);
    this.processing.onRetry = () => this.retryProcessing();
    this.processing.onCancel = () => this.cancelFailedProject();
    this._bind();
  }

  _bind() {
    const openCreate = () => {
      const modal = this.els.modalCreate;
      if (!modal) {
        alert('Projektin luontivalikko puuttuu. Päivitä sivu (Ctrl+Shift+R).');
        return;
      }
      try {
        modal.showModal();
      } catch (err) {
        console.error('showModal failed', err);
        alert(`Projektin luonti epäonnistui: ${err.message}`);
      }
    };

    this.els.btnNewProject?.addEventListener('click', openCreate);
    this.els.btnNewEmpty?.addEventListener('click', openCreate);
    this.els.btnNewFromSwitcher?.addEventListener('click', () => {
      this.els.modalProjects?.close();
      openCreate();
    });
    this.els.btnProjects?.addEventListener('click', () => this.openSwitcher());
    this.els.btnBrowseEmpty?.addEventListener('click', () => this.openSwitcher());

    this.els.modalProjects?.querySelectorAll('[data-close="modal-projects"]').forEach((b) => {
      b.addEventListener('click', () => this.els.modalProjects?.close());
    });
    this.els.modalCreate?.querySelectorAll('[data-close="modal-create"]').forEach((b) => {
      b.addEventListener('click', () => this.els.modalCreate?.close());
    });

    this.els.projectSearch?.addEventListener('input', () => {
      this.renderSwitcherList(this.els.projectSearch.value);
    });

    this.els.formCreate?.addEventListener('submit', (e) => {
      e.preventDefault();
      this.submitCreate();
    });

    this.els.btnPickFiles?.addEventListener('click', () => this.els.createFiles?.click());
    this.els.createFiles?.addEventListener('change', () => {
      this.updateFileList(this.els.createFiles.files);
    });

    const dz = this.els.dropZone;
    if (dz) {
      dz.addEventListener('dragover', (e) => { e.preventDefault(); dz.classList.add('dragover'); });
      dz.addEventListener('dragleave', () => dz.classList.remove('dragover'));
      dz.addEventListener('drop', (e) => {
        e.preventDefault();
        dz.classList.remove('dragover');
        if (e.dataTransfer.files.length) this.updateFileList(e.dataTransfer.files);
      });
    }
  }

  pendingFiles = { blueprint: null, annotations: null };

  updateFileList(fileList) {
    this.pendingFiles = { blueprint: null, annotations: null };
    const ul = this.els.uploadFileList;
    ul.innerHTML = '';
    for (const f of fileList) {
      const ext = f.name.toLowerCase();
      if (ext.endsWith('.json')) this.pendingFiles.annotations = f;
      else if (ext.endsWith('.pdf') || ext.endsWith('.png') || ext.endsWith('.jpg') || ext.endsWith('.jpeg')) {
        if (!this.pendingFiles.blueprint) this.pendingFiles.blueprint = f;
      }
      const li = document.createElement('li');
      li.textContent = f.name;
      ul.appendChild(li);
    }
  }

  async submitCreate() {
    const name = this.els.createName.value.trim();
    if (!name) return alert('Enter a project name');
    if (!this.pendingFiles.blueprint) return alert('Upload a PDF or PNG blueprint');

    this.els.modalCreate.close();
    this.processing.begin(name);

    try {
      const rec = await api.createProject(name, this.pendingFiles.blueprint, this.pendingFiles.annotations);
      this.currentId = rec.project_id;
      this.processing.projectId = rec.project_id;
      this.processing.projectName = name;
      this.els.createName.value = '';
      this.els.uploadFileList.innerHTML = '';
      this.pendingFiles = { blueprint: null, annotations: null };
      this.processing.update(rec.processing || { state: 'uploading', percent: 10 });
      this.pollUntilReady(rec.project_id);
    } catch (err) {
      this.processing.showError({ step: 'Uploading blueprint' }, err.message);
    }
  }

  pollUntilReady(id) {
    clearInterval(this.pollTimer);
    this.pollTimer = setInterval(async () => {
      try {
        const st = await api.getProjectStatus(id);
        if (st.state === 'complete') {
          clearInterval(this.pollTimer);
          this.processing.showComplete();
          await new Promise((r) => setTimeout(r, 500));
          this.processing.hide();
          await this.openProject(id);
        } else if (st.state === 'failed') {
          clearInterval(this.pollTimer);
          this.processing.showError(st, st.error);
        } else {
          this.processing.update(st);
        }
      } catch (err) {
        clearInterval(this.pollTimer);
        this.processing.showError({ step: 'Processing' }, err.message);
      }
    }, 800);
  }

  async retryProcessing() {
    const id = this.processing.projectId || this.currentId;
    if (!id) return;
    try {
      const rec = await api.retryProject(id);
      this.processing.begin(rec.project_name, id);
      this.processing.update(rec.processing);
      this.pollUntilReady(id);
    } catch (err) {
      this.processing.showError({ step: 'Retry' }, err.message);
    }
  }

  async cancelFailedProject() {
    const id = this.processing.projectId || this.currentId;
    if (!id) {
      this.processing.hide();
      return;
    }
    if (!confirm('Delete this failed project?')) return;
    try {
      await api.deleteProject(id);
      if (this.currentId === id) {
        this.currentId = null;
        this.cb.onProjectClosed?.();
      }
      this.processing.hide();
    } catch (err) {
      alert(err.message);
    }
  }

  async openSwitcher() {
    await this.renderSwitcherList(this.els.projectSearch.value);
    this.els.modalProjects.showModal();
  }

  async renderSwitcherList(query) {
    const list = this.els.projectSwitcherList;
    list.innerHTML = '';
    try {
      const projects = await api.listProjects(query);
      if (!projects.length) {
        list.innerHTML = '<li class="empty-msg">No projects yet. Create one to get started.</li>';
        return;
      }
      for (const p of projects) {
        const li = document.createElement('li');
        li.className = 'project-row' + (p.project_id === this.currentId ? ' active' : '');
        const statusLabel = p.status === 'approved' ? 'Approved' : 'Review Required';
        const proc = p.processing?.state;
        const procNote = proc && proc !== 'complete' && proc !== 'failed' ? ` · ${p.processing.step}` : '';
        li.innerHTML = `
          <div class="project-row-main">
            <strong class="project-name" data-rename="${p.project_id}" title="Double-click to rename">${escapeHtml(p.project_name)}</strong>
            <span class="project-row-meta">Bathrooms: ${p.total_bathrooms} · Approved: ${p.approved_count} / ${p.total_bathrooms}</span>
            <span class="project-row-status">${statusLabel}${procNote}</span>
            <span class="project-row-dates">${formatDate(p.created_at)} · Updated ${formatDate(p.updated_at)}</span>
          </div>
          <div class="project-row-actions">
            <button type="button" class="btn secondary btn-sm" data-open="${p.project_id}">Open</button>
            <button type="button" class="btn ghost btn-sm" data-rename-btn="${p.project_id}">Rename</button>
            <button type="button" class="btn ghost btn-sm" data-delete="${p.project_id}">Delete</button>
          </div>`;
        list.appendChild(li);
      }
      list.querySelectorAll('[data-open]').forEach((btn) => {
        btn.onclick = async () => {
          this.els.modalProjects.close();
          await this.openProject(btn.dataset.open);
        };
      });
      list.querySelectorAll('[data-rename-btn]').forEach((btn) => {
        btn.onclick = () => this.promptRename(btn.dataset.renameBtn, query);
      });
      list.querySelectorAll('.project-name').forEach((el) => {
        el.ondblclick = () => this.promptRename(el.dataset.rename, query);
      });
      list.querySelectorAll('[data-delete]').forEach((btn) => {
        btn.onclick = async () => {
          if (!confirm('Delete this project?')) return;
          await api.deleteProject(btn.dataset.delete);
          if (this.currentId === btn.dataset.delete) {
            this.currentId = null;
            this.cb.onProjectClosed?.();
          }
          await this.renderSwitcherList(query);
        };
      });
    } catch (err) {
      list.innerHTML = `<li class="empty-msg error">${escapeHtml(err.message)}</li>`;
    }
  }

  async openProject(id) {
    try {
      const rec = await api.getProject(id);
      if (rec.processing?.state === 'failed') {
        this.currentId = id;
        this.processing.begin(rec.project_name, id);
        this.processing.showError(rec.processing, rec.processing.error);
        return;
      }
      if (rec.processing?.state !== 'complete') {
        this.currentId = id;
        this.processing.begin(rec.project_name, id);
        this.processing.update(rec.processing || { state: 'uploading', percent: 10 });
        this.pollUntilReady(id);
        return;
      }
      this.currentId = id;
      this.els.currentProjectLabel.textContent = rec.project_name;
      const review = await api.getReview(id);
      const imgRel = cleanBlueprintPath(rec);
      const imgURL = api.blueprintURL(id, imgRel);
      await this.cb.onProjectLoaded(id, rec, review, imgURL);
    } catch (err) {
      console.error('openProject failed', err);
      alert(`Projektin avaaminen epäonnistui: ${err.message}`);
    }
  }

  async promptRename(id, query) {
    const rec = await api.getProject(id);
    const name = prompt('Rename project', rec.project_name);
    if (!name || name.trim() === rec.project_name) return;
    const updated = await api.renameProject(id, name.trim());
    if (this.currentId === id) {
      this.els.currentProjectLabel.textContent = updated.project_name;
      this.cb.onProjectRenamed?.(updated.project_name);
    }
    await this.renderSwitcherList(query);
  }

  async saveReview(review) {
    if (!this.currentId) return;
    await api.saveReview(this.currentId, review);
  }

  get currentProjectId() {
    return this.currentId;
  }
}

function escapeHtml(s) {
  return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function formatDate(iso) {
  if (!iso) return '—';
  try {
    return new Date(iso).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
  } catch {
    return iso;
  }
}
