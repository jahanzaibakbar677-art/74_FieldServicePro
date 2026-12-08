import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  labelize,
  formatMoney,
  toLocalInput,
  fromLocalInput,
  cleanParams,
  formatDateTime,
} from './format.js';

test('labelize turns snake_case codes into sentence case', () => {
  assert.equal(labelize('in_progress'), 'In progress');
  assert.equal(labelize(''), '—');
  assert.equal(labelize(null), '—');
});

test('formatMoney renders cents as dollars', () => {
  assert.equal(formatMoney(2450), '$24.50');
  assert.equal(formatMoney(0), '$0.00');
  assert.equal(formatMoney(undefined), '$0.00');
});

test('datetime-local round trip keeps the same instant', () => {
  const iso = new Date(2026, 11, 2, 14, 30).toISOString();
  const local = toLocalInput(iso);
  assert.equal(local, '2026-12-02T14:30');
  assert.equal(fromLocalInput(local), iso);
});

test('empty and invalid datetimes are handled', () => {
  assert.equal(toLocalInput(''), '');
  assert.equal(toLocalInput('not-a-date'), '');
  assert.equal(fromLocalInput(''), undefined);
  assert.equal(formatDateTime('not-a-date'), '—');
});

test('cleanParams drops empty values but keeps zero', () => {
  assert.deepEqual(
    cleanParams({ q: '', status: undefined, page: 0, priority: 'high', technician_id: null }),
    { page: 0, priority: 'high' },
  );
});
