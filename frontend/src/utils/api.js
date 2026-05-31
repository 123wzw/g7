const API_BASE = process.env.REACT_APP_API_URL || 'http://localhost:8080/api';

async function request(endpoint, options = {}) {
  const response = await fetch(`${API_BASE}${endpoint}`, {
    ...options,
    headers: {
      'Content-Type': 'application/json',
      ...options.headers,
    },
  });

  if (!response.ok) {
    throw new Error(`HTTP error! status: ${response.status}`);
  }

  return response.json();
}

export const api = {
  health: () => request('/health'),

  getProcesses: (params = {}) => {
    const query = new URLSearchParams(params).toString();
    return request(`/processes${query ? `?${query}` : ''}`);
  },

  getCPUCores: (params = {}) => {
    const query = new URLSearchParams(params).toString();
    return request(`/cpu-cores${query ? `?${query}` : ''}`);
  },

  getHistoricalData: (params = {}) => {
    const query = new URLSearchParams(params).toString();
    return request(`/historical${query ? `?${query}` : ''}`);
  },

  getHeatmapData: (params = {}) => {
    const query = new URLSearchParams(params).toString();
    return request(`/heatmap${query ? `?${query}` : ''}`);
  },

  getStackSamples: (params = {}) => {
    const query = new URLSearchParams(params).toString();
    return request(`/stack-samples${query ? `?${query}` : ''}`);
  },

  startReplay: (control) =>
    request('/replay', {
      method: 'POST',
      body: JSON.stringify(control),
    }),

  stopReplay: () =>
    request('/replay', {
      method: 'POST',
      body: JSON.stringify({ action: 'stop' }),
    }),

  pauseReplay: () =>
    request('/replay', {
      method: 'POST',
      body: JSON.stringify({ action: 'pause' }),
    }),

  resumeReplay: () =>
    request('/replay', {
      method: 'POST',
      body: JSON.stringify({ action: 'resume' }),
    }),
};

export default api;
