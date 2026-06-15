/** @typedef {{ id: string, label: string, percent: number }} ProcStep */

/** @type {ProcStep[]} */
export const PROCESSING_STEPS = [
  { id: 'uploading', label: 'Uploading blueprint', percent: 10 },
  { id: 'converting_pdf', label: 'Converting PDF to image', percent: 25 },
  { id: 'running_ocr', label: 'Running OCR', percent: 40 },
  { id: 'finding_labels', label: 'Finding bathroom labels', percent: 55 },
  { id: 'detecting_fixtures', label: 'Detecting fixtures', percent: 70 },
  { id: 'generating_annotations', label: 'Generating annotations', percent: 85 },
  { id: 'preparing_review', label: 'Preparing review project', percent: 95 },
  { id: 'complete', label: 'Complete', percent: 100 },
];

const LEGACY_STATE = {
  processing_blueprint: 'converting_pdf',
  detecting_bathrooms: 'finding_labels',
  generating_review: 'preparing_review',
};

export function normalizeState(state) {
  return LEGACY_STATE[state] || state || 'uploading';
}

export function stepIndex(state) {
  const id = normalizeState(state);
  const idx = PROCESSING_STEPS.findIndex((s) => s.id === id);
  return idx >= 0 ? idx : 0;
}

export function stepLabel(state) {
  const id = normalizeState(state);
  return PROCESSING_STEPS.find((s) => s.id === id)?.label || state || 'Processing...';
}

export function stepPercent(status) {
  if (status?.percent > 0) return Math.min(100, status.percent);
  return PROCESSING_STEPS.find((s) => s.id === normalizeState(status?.state))?.percent || 5;
}

/**
 * @param {number} startMs
 * @param {number} percent 0-100
 */
export function estimateRemaining(startMs, percent) {
  if (!startMs || percent < 8) return 'Estimating time...';
  const elapsed = (Date.now() - startMs) / 1000;
  if (elapsed < 2 || percent <= 0) return 'Estimating time...';
  const progress = percent / 100;
  const total = elapsed / progress;
  const remaining = Math.max(0, total - elapsed);
  if (remaining < 3) return 'Almost done...';
  if (remaining < 60) return `~${Math.round(remaining)} seconds`;
  const mins = Math.ceil(remaining / 60);
  return `~${mins} minute${mins === 1 ? '' : 's'}`;
}

export class ProcessingUI {
  /** @param {Record<string, HTMLElement>} els */
  constructor(els) {
    this.els = els;
    this.startMs = 0;
    this.projectId = null;
    this.projectName = '';
    this.failedState = '';
    this.onRetry = null;
    this.onCancel = null;

    this.els.processingRetry?.addEventListener('click', () => this.onRetry?.());
    this.els.processingCancel?.addEventListener('click', () => this.onCancel?.());
  }

  begin(projectName, projectId = null) {
    this.projectName = projectName;
    this.projectId = projectId;
    this.startMs = Date.now();
    this.failedState = '';
    this.els.processingOverlay.classList.remove('hidden');
    this.els.processingBody?.classList.remove('hidden');
    this.els.processingErrorPanel?.classList.add('hidden');
    this.update({
      state: 'uploading',
      step: 'Uploading blueprint',
      percent: 10,
    });
  }

  /** @param {{ state?: string, step?: string, percent?: number, error?: string, failed_state?: string }} status */
  update(status) {
    const state = normalizeState(status.state);
    const percent = stepPercent(status);
    const stepText = status.step || stepLabel(state);

    this.els.processingProjectName.textContent = this.projectName;
    this.els.processingStep.textContent = stepText;
    this.els.processingPercent.textContent = `${percent}%`;
    this.els.processingFill.style.width = `${percent}%`;
    this.els.processingEta.textContent = estimateRemaining(this.startMs, percent);
    this.renderChecklist(state);
  }

  renderChecklist(currentState) {
    const list = this.els.processingSteps;
    if (!list) return;
    list.innerHTML = '';
    const currentIdx = currentState === 'complete'
      ? PROCESSING_STEPS.length
      : stepIndex(currentState);

    for (let i = 0; i < PROCESSING_STEPS.length - 1; i++) {
      const step = PROCESSING_STEPS[i];
      let icon = '○';
      let cls = 'pending';

      if (currentState === 'complete' || i < currentIdx) {
        icon = '✓';
        cls = 'done';
      } else if (i === currentIdx) {
        icon = '⏳';
        cls = 'active';
      }

      const li = document.createElement('li');
      li.className = cls;
      li.innerHTML = `<span class="step-icon">${icon}</span><span class="step-label">${step.label}</span>`;
      list.appendChild(li);
    }
  }

  showComplete() {
    this.update({ state: 'complete', step: 'Complete', percent: 100 });
    const list = this.els.processingSteps;
    if (list) {
      list.innerHTML = '';
      for (const step of PROCESSING_STEPS) {
        const li = document.createElement('li');
        li.className = 'done';
        li.innerHTML = `<span class="step-icon">✓</span><span class="step-label">${step.label}</span>`;
        list.appendChild(li);
      }
    }
    this.els.processingEta.textContent = 'Opening review workspace...';
  }

  /** @param {{ error?: string, failed_state?: string, step?: string }} status */
  showError(status, message) {
    this.failedState = status.failed_state || status.state || '';
    const failedLabel = stepLabel(this.failedState) || status.step || 'Unknown step';
    const msg = message || status.error || 'Processing failed';

    this.els.processingBody?.classList.add('hidden');
    this.els.processingErrorPanel?.classList.remove('hidden');
    this.els.processingErrorTitle.textContent = 'Processing failed';
    this.els.processingFailedStep.textContent = failedLabel;
    this.els.processingErrorMessage.textContent = msg;
  }

  hide() {
    this.els.processingOverlay.classList.add('hidden');
    this.els.processingBody?.classList.remove('hidden');
    this.els.processingErrorPanel?.classList.add('hidden');
  }
}
