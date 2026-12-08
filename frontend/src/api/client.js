// Thin wrapper around the REST API. All calls go to /api/v1 (proxied to the Go backend).

const BASE = '/api/v1';
const TOKEN_KEY = 'fsp.token';

export class ApiError extends Error {
  constructor(status, message, fields = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.fields = fields;
  }
}

export const tokenStore = {
  get: () => window.localStorage.getItem(TOKEN_KEY),
  set: (token) => window.localStorage.setItem(TOKEN_KEY, token),
  clear: () => window.localStorage.removeItem(TOKEN_KEY),
};

function query(params = {}) {
  const usable = Object.entries(params).filter(([, v]) => v !== undefined && v !== null && v !== '');
  if (usable.length === 0) return '';
  return '?' + new URLSearchParams(usable.map(([k, v]) => [k, String(v)])).toString();
}

async function request(method, path, body) {
  const headers = { Accept: 'application/json' };
  const token = tokenStore.get();
  if (token) headers.Authorization = `Bearer ${token}`;
  if (body !== undefined) headers['Content-Type'] = 'application/json';

  let response;
  try {
    response = await fetch(BASE + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'Network error: the server could not be reached.');
  }

  const text = await response.text();
  const data = text ? JSON.parse(text) : null;

  if (!response.ok) {
    if (response.status === 401 && token && !path.startsWith('/auth/login')) {
      tokenStore.clear();
      window.dispatchEvent(new Event('fsp:signed-out'));
    }
    throw new ApiError(response.status, data?.error || `Request failed (${response.status})`, data?.fields || {});
  }
  return data;
}

const get = (path, params) => request('GET', path + query(params));
const post = (path, body) => request('POST', path, body);
const put = (path, body) => request('PUT', path, body);

export const api = {
  login: (email, password) => post('/auth/login', { email, password }),
  me: () => get('/auth/me'),
  stats: () => get('/dashboard/stats'),

  workOrders: (params) => get('/work-orders', params),
  workOrder: (id) => get(`/work-orders/${id}`),
  createWorkOrder: (body) => post('/work-orders', body),
  assignWorkOrder: (id, technicianId) => post(`/work-orders/${id}/assign`, { technician_id: technicianId ?? null }),
  scheduleWorkOrder: (id, scheduledAt) => post(`/work-orders/${id}/schedule`, { scheduled_at: scheduledAt }),
  changeStatus: (id, status, note = '') => post(`/work-orders/${id}/status`, { status, note }),
  completeWorkOrder: (id, report) => post(`/work-orders/${id}/complete`, report),
  workOrderReport: (id) => get(`/work-orders/${id}/report`),
  recordParts: (id, partId, quantity) => post(`/work-orders/${id}/parts`, { part_id: partId, quantity }),
  workOrderEvents: (id) => get(`/work-orders/${id}/events`),

  customers: (params) => get('/customers', params),
  customer: (id) => get(`/customers/${id}`),
  createCustomer: (body) => post('/customers', body),
  locations: (customerId) => get(`/customers/${customerId}/locations`),
  createLocation: (customerId, body) => post(`/customers/${customerId}/locations`, body),

  equipment: (params) => get('/equipment', params),
  equipmentItem: (id) => get(`/equipment/${id}`),
  createEquipment: (body) => post('/equipment', body),
  equipmentHistory: (id, params) => get(`/equipment/${id}/history`, params),

  parts: (params) => get('/parts', params),
  createPart: (body) => post('/parts', body),
  adjustPart: (id, delta, reason) => post(`/parts/${id}/adjustments`, { delta, reason }),
  partMovements: (id) => get(`/parts/${id}/movements`),

  users: (params) => get('/users', params),
  createUser: (body) => post('/users', body),
  updateUser: (id, body) => put(`/users/${id}`, body),
};
