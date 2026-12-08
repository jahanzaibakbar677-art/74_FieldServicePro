// Mirrors the backend workflow rules so the UI only offers actions the API will accept.
// The server remains the authority; these checks just avoid dead buttons.

export const ROLES = {
  ADMIN: 'administrator',
  DISPATCHER: 'dispatcher',
  TECHNICIAN: 'technician',
};

export const STATUS_LABELS = {
  new: 'New',
  scheduled: 'Scheduled',
  in_progress: 'In progress',
  on_hold: 'On hold',
  completed: 'Completed',
  cancelled: 'Cancelled',
};

export const PRIORITY_LABELS = {
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  urgent: 'Urgent',
};

export const WORK_TYPE_LABELS = {
  repair: 'Repair',
  maintenance: 'Maintenance',
  installation: 'Installation',
  inspection: 'Inspection',
};

export const ALL_STATUSES = Object.keys(STATUS_LABELS);

export function isManager(role) {
  return role === ROLES.ADMIN || role === ROLES.DISPATCHER;
}

export function isOpen(status) {
  return status !== 'completed' && status !== 'cancelled';
}

// availableActions returns the action keys the current user may perform on a work order.
export function availableActions(wo, user) {
  if (!wo || !user) return [];
  const manager = isManager(user.role);
  const assignedToMe = wo.technician_id === user.id;
  const mayWork = manager || (user.role === ROLES.TECHNICIAN && assignedToMe);
  const actions = [];

  if (manager && isOpen(wo.status) && wo.status !== 'in_progress') actions.push('assign');
  if (manager && (wo.status === 'new' || wo.status === 'scheduled') && wo.technician_id) actions.push('schedule');
  if (mayWork && wo.technician_id && (wo.status === 'scheduled' || wo.status === 'on_hold')) actions.push('start');
  if (mayWork && (wo.status === 'scheduled' || wo.status === 'in_progress')) actions.push('hold');
  if (mayWork && wo.status === 'in_progress') actions.push('complete', 'parts');
  if (manager && (wo.status === 'new' || wo.status === 'scheduled' || wo.status === 'on_hold')) actions.push('cancel');
  return actions;
}

// nextStatusFor maps a generic status action to the status it moves the job to.
export const ACTION_TARGET = {
  start: 'in_progress',
  hold: 'on_hold',
  cancel: 'cancelled',
};

export function canViewWorkOrder(wo, user) {
  if (!user) return false;
  if (isManager(user.role)) return true;
  return wo.technician_id === user.id;
}

// slaState describes how urgent a deadline is, for badges and sorting hints.
export function slaState(wo, now = new Date()) {
  if (!wo.deadline_at || !isOpen(wo.status)) return 'none';
  const deadline = new Date(wo.deadline_at);
  if (deadline < now) return 'overdue';
  const hours = (deadline - now) / 36e5;
  return hours <= 24 ? 'due-soon' : 'on-track';
}
