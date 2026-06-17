import { fi } from './i18n.js';
import {
  ensureTrainingMeta,
  isProjectReviewComplete,
  markTrainingExported,
  markTrainingPromptShown,
  projectFixtureTotals,
  projectProgress,
} from './store.js';
import * as api from './api.js';

const SESSION_PREFIX = 'cleor_training_prompt_';

/**
 * @param {import('./store.js').Project} project
 * @param {string} projectId
 * @param {object} els
 * @param {() => Promise<void>} saveReview
 */
export function maybeShowTrainingPrompt(project, projectId, els, saveReview) {
  if (!project || !projectId || !els.modalTrainingPrompt) return;

  ensureTrainingMeta(project);
  const te = project.meta.training_export;

  if (!isProjectReviewComplete(project)) return;
  if (te.exported) return;
  if (te.training_prompt_shown) return;
  if (sessionStorage.getItem(`${SESSION_PREFIX}${projectId}`)) return;

  sessionStorage.setItem(`${SESSION_PREFIX}${projectId}`, '1');
  populatePromptSummary(project, els);
  showPromptState(els, 'prompt');
  els.modalTrainingPrompt.showModal();
}

function populatePromptSummary(project, els) {
  const prog = projectProgress(project);
  const totals = projectFixtureTotals(project, { approvedOnly: true });
  if (els.trainingPromptApproved) els.trainingPromptApproved.textContent = String(prog.approved);
  if (els.trainingPromptRejected) els.trainingPromptRejected.textContent = String(prog.rejected);
  if (els.trainingPromptToilet) els.trainingPromptToilet.textContent = String(totals.toilet);
  if (els.trainingPromptSink) els.trainingPromptSink.textContent = String(totals.sink);
  if (els.trainingPromptUrinal) els.trainingPromptUrinal.textContent = String(totals.urinal);
}

function showPromptState(els, state) {
  els.trainingPromptBody?.classList.toggle('hidden', state !== 'prompt');
  els.trainingPromptSuccess?.classList.toggle('hidden', state !== 'success');
  els.trainingPromptError?.classList.toggle('hidden', state !== 'error');
  els.trainingPromptActions?.classList.toggle('hidden', state !== 'prompt');
  els.trainingPromptSuccessActions?.classList.toggle('hidden', state !== 'success');
  els.trainingPromptErrorActions?.classList.toggle('hidden', state !== 'error');
}

/**
 * @param {import('./store.js').Project} project
 * @param {string} projectId
 * @param {object} els
 * @param {() => Promise<void>} saveReview
 */
export async function dismissTrainingPrompt(project, projectId, els, saveReview) {
  markTrainingPromptShown(project);
  try {
    await saveReview();
  } catch (err) {
    console.warn('Save training prompt state failed', err);
  }
  els.modalTrainingPrompt?.close();
}

/**
 * @param {import('./store.js').Project} project
 * @param {string} projectId
 * @param {object} els
 * @param {() => Promise<void>} saveReview
 * @param {(project: import('./store.js').Project) => void} onUpdated
 */
export async function confirmTrainingExport(project, projectId, els, saveReview, onUpdated) {
  if (!projectId) return;
  const btn = els.btnTrainingExportConfirm;
  if (btn) {
    btn.disabled = true;
    btn.textContent = fi.trainingExporting;
  }
  if (els.trainingPromptErrorMsg) els.trainingPromptErrorMsg.textContent = '';

  try {
    const result = await api.exportTrainingDataset(projectId);
    markTrainingExported(project, {
      version: result.version,
      exportedAt: new Date().toISOString(),
    });
    await saveReview();
    onUpdated?.(project);

    const stats = result.training_stats;
    if (els.trainingSuccessStats && stats) {
      const ready = stats.readiness?.ready ? 'KYLLÄ' : 'EI';
      const approved = stats.readiness?.current_rooms ?? stats.approved_rooms ?? 0;
      const target = stats.readiness?.target_rooms ?? 500;
      els.trainingSuccessStats.textContent = [
        `Hyväksytyt huoneet: ${approved} / ${target}`,
        `Piirustuksia: ${stats.blueprint_count ?? 0}`,
        `Valmis tekoälykoulutukseen: ${ready}`,
      ].join('\n');
    }

    showPromptState(els, 'success');
  } catch (err) {
    if (els.trainingPromptErrorMsg) {
      els.trainingPromptErrorMsg.textContent = err.message || fi.trainingExportFailed;
    }
    showPromptState(els, 'error');
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.textContent = fi.trainingAddToDataset;
    }
  }
}

export function bindTrainingPrompt(els, getContext) {
  els.btnTrainingExportConfirm?.addEventListener('click', async () => {
    const ctx = getContext();
    if (!ctx.project || !ctx.projectId) return;
    await confirmTrainingExport(
      ctx.project,
      ctx.projectId,
      els,
      ctx.saveReview,
      ctx.onUpdated,
    );
  });

  els.btnTrainingDismiss?.addEventListener('click', async () => {
    const ctx = getContext();
    if (!ctx.project || !ctx.projectId) return;
    await dismissTrainingPrompt(ctx.project, ctx.projectId, els, ctx.saveReview);
  });

  els.btnTrainingSuccessClose?.addEventListener('click', () => {
    els.modalTrainingPrompt?.close();
  });

  els.btnTrainingErrorClose?.addEventListener('click', () => {
    showPromptState(els, 'prompt');
  });
}
