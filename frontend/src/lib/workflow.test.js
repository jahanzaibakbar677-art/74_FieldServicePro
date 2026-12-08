import { test } from 'node:test';
import assert from 'node:assert/strict';
import { availableActions, canViewWorkOrder, slaState, isManager, ROLES } from './workflow.js';

const admin = { id: 1, role: ROLES.ADMIN };
const dispatcher = { id: 2, role: ROLES.DISPATCHER };
const techA = { id: 10, role: ROLES.TECHNICIAN };
const techB = { id: 11, role: ROLES.TECHNICIAN };

const scheduledToA = { status: 'scheduled', technician_id: 10 };
const inProgressToA = { status: 'in_progress', technician_id: 10 };
const newUnassigned = { status: 'new', technician_id: null };
const completed = { status: 'completed', technician_id: 10 };

test('managers can assign, schedule and cancel open jobs', () => {
  assert.deepEqual(availableActions(newUnassigned, dispatcher), ['assign', 'cancel']);
  assert.ok(availableActions(scheduledToA, admin).includes('schedule'));
  assert.ok(availableActions(scheduledToA, admin).includes('cancel'));
});

test('an assigned technician can start, pause and complete their own job', () => {
  assert.ok(availableActions(scheduledToA, techA).includes('start'));
  assert.ok(availableActions(inProgressToA, techA).includes('complete'));
  assert.ok(availableActions(inProgressToA, techA).includes('parts'));
  assert.ok(availableActions(inProgressToA, techA).includes('hold'));
});

test('technicians never see management actions', () => {
  for (const wo of [scheduledToA, inProgressToA, newUnassigned]) {
    const actions = availableActions(wo, techA);
    assert.ok(!actions.includes('assign'));
    assert.ok(!actions.includes('cancel'));
    assert.ok(!actions.includes('schedule'));
  }
});

test('another technician gets no actions on a job that is not theirs', () => {
  assert.deepEqual(availableActions(inProgressToA, techB), []);
  assert.equal(canViewWorkOrder(inProgressToA, techB), false);
  assert.equal(canViewWorkOrder(inProgressToA, techA), true);
});

test('completed jobs offer no actions', () => {
  assert.deepEqual(availableActions(completed, admin), []);
});

test('start requires an assigned technician', () => {
  assert.ok(!availableActions({ status: 'scheduled', technician_id: null }, admin).includes('start'));
});

test('isManager only matches administrators and dispatchers', () => {
  assert.equal(isManager(ROLES.ADMIN), true);
  assert.equal(isManager(ROLES.DISPATCHER), true);
  assert.equal(isManager(ROLES.TECHNICIAN), false);
});

test('slaState distinguishes overdue, due soon and on track', () => {
  const now = new Date('2026-12-02T12:00:00Z');
  const at = (hours) => new Date(now.getTime() + hours * 36e5).toISOString();
  assert.equal(slaState({ status: 'new', deadline_at: at(-1) }, now), 'overdue');
  assert.equal(slaState({ status: 'new', deadline_at: at(5) }, now), 'due-soon');
  assert.equal(slaState({ status: 'new', deadline_at: at(72) }, now), 'on-track');
  assert.equal(slaState({ status: 'completed', deadline_at: at(-1) }, now), 'none');
});
