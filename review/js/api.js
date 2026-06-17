const API = '/api';

async function request(path, options = {}) {
  const res = await fetch(`${API}${path}`, options);
  if (!res.ok) {
    let msg = res.statusText;
    try {
      const body = await res.json();
      if (body.error) msg = body.error;
    } catch (_) { /* ignore */ }
    throw new Error(msg);
  }
  if (res.status === 204) return null;
  const ct = res.headers.get('content-type') || '';
  if (ct.includes('application/json')) return res.json();
  return res;
}

export function listProjects(query = '') {
  const q = query ? `?q=${encodeURIComponent(query)}` : '';
  return request(`/projects${q}`);
}

export function getProject(id) {
  return request(`/projects/${id}`);
}

export function getProjectStatus(id) {
  return request(`/projects/${id}/status`);
}

export function getReview(id) {
  return request(`/projects/${id}/review`);
}

export function saveReview(id, review) {
  return request(`/projects/${id}/review`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(review),
  });
}

export function createProject(name, blueprintFile, annotationsFile) {
  const fd = new FormData();
  fd.append('project_name', name);
  fd.append('blueprint', blueprintFile);
  if (annotationsFile) fd.append('annotations', annotationsFile);
  return request('/projects', { method: 'POST', body: fd });
}

export function renameProject(id, name) {
  return request(`/projects/${id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ project_name: name }),
  });
}

export function deleteProject(id) {
  return request(`/projects/${id}`, { method: 'DELETE' });
}

export function retryProject(id) {
  return request(`/projects/${id}/retry`, { method: 'POST' });
}

export function exportTrainingDataset(id) {
  return request(`/projects/${id}/export-dataset`, { method: 'POST' });
}

export function getTrainingStats() {
  return request('/training/stats');
}

export function blueprintURL(projectId, relPath) {
  return `${API}/projects/${projectId}/files/${relPath}`;
}

export function hasAPI() {
  return true;
}
