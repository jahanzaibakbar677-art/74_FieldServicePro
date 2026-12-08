import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '../api/client.js';
import { useAuth } from '../auth/AuthContext.jsx';
import { Alert, Field, Loading, PageHeader, PriorityBadge, StatusBadge } from '../components/ui.jsx';
import { formatDateTime, fromLocalInput, labelize, toLocalInput } from '../lib/format.js';
import { useAsync } from '../lib/useAsync.js';
import { ACTION_TARGET, availableActions, isManager, WORK_TYPE_LABELS } from '../lib/workflow.js';

const ACTION_LABELS = { start: 'Start / resume job', hold: 'Put on hold', cancel: 'Cancel job' };

export default function WorkOrderDetailPage() {
  const { id } = useParams();
  const { user } = useAuth();
  const manager = isManager(user.role);

  const detail = useAsync(async () => {
    const [wo, events, report] = await Promise.all([
      api.workOrder(id),
      api.workOrderEvents(id),
      api.workOrderReport(id).catch(() => null),
    ]);
    return { wo, events, report };
  }, [id]);

  const technicians = useAsync(
    () => (manager ? api.users({ role: 'technician', active: 'true', page_size: 100 }) : Promise.resolve({ items: [] })),
    [manager],
  );
  const parts = useAsync(() => api.parts({ page_size: 100 }), []);

  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [techId, setTechId] = useState('');
  const [scheduleAt, setScheduleAt] = useState('');
  const [note, setNote] = useState('');
  const [report, setReport] = useState({ summary: '', findings: '', resolution: '', labor_minutes: '' });
  const [usage, setUsage] = useState({ part_id: '', quantity: '1' });
  const [fields, setFields] = useState({});

  if (detail.loading) return <Loading />;
  if (detail.error) return <Alert>{detail.error.message}</Alert>;

  const { wo, events, report: existingReport } = detail.data;
  const actions = availableActions(wo, user);

  async function run(label, fn) {
    setError('');
    setNotice('');
    setFields({});
    setBusy(true);
    try {
      await fn();
      setNotice(label);
      detail.reload();
    } catch (err) {
      setError(err.message);
      setFields(err.fields || {});
    } finally {
      setBusy(false);
    }
  }

  const assign = () => run('Technician updated.', () => api.assignWorkOrder(wo.id, techId ? Number(techId) : null));
  const schedule = () => {
    const iso = fromLocalInput(scheduleAt);
    if (!iso) {
      setError('Choose a valid date and time to schedule this job.');
      return;
    }
    return run('Job scheduled.', () => api.scheduleWorkOrder(wo.id, iso));
  };
  const change = (action) => run(`Status changed to ${labelize(ACTION_TARGET[action])}.`, () =>
    api.changeStatus(wo.id, ACTION_TARGET[action], note),
  );
  const complete = (event) => {
    event.preventDefault();
    run('Job completed and report saved.', () =>
      api.completeWorkOrder(wo.id, {
        summary: report.summary,
        findings: report.findings,
        resolution: report.resolution,
        labor_minutes: Number(report.labor_minutes) || 0,
      }),
    );
  };
  const recordParts = (event) => {
    event.preventDefault();
    run('Part usage recorded.', () => api.recordParts(wo.id, Number(usage.part_id), Number(usage.quantity)));
  };

  const fieldError = (name) => fields[name];

  return (
    <>
      <PageHeader
        title={`${wo.number} · ${wo.title}`}
        actions={<Link className="btn btn-ghost" to="/work-orders">← All work orders</Link>}
      >
        <StatusBadge status={wo.status} /> <PriorityBadge priority={wo.priority} />{' '}
        {wo.overdue ? <span className="flag">Overdue</span> : null}
      </PageHeader>

      <Alert>{error}</Alert>
      <Alert kind="success">{notice}</Alert>

      <div className="grid-2">
        <section className="card">
          <h2>Details</h2>
          <dl className="kv">
            <dt>Customer</dt><dd>{wo.customer_name}</dd>
            <dt>Location</dt><dd>{wo.location_name}</dd>
            <dt>Equipment</dt>
            <dd>
              {wo.equipment_id ? <Link to={`/equipment/${wo.equipment_id}`}>{wo.equipment_name}</Link> : <span className="muted">None specified</span>}
            </dd>
            <dt>Type</dt><dd>{WORK_TYPE_LABELS[wo.type] || labelize(wo.type)}</dd>
            <dt>Technician</dt><dd>{wo.technician_name || <span className="muted">Unassigned</span>}</dd>
            <dt>Scheduled</dt><dd>{formatDateTime(wo.scheduled_at)}</dd>
            <dt>Deadline</dt><dd>{formatDateTime(wo.deadline_at)}</dd>
            <dt>Completed</dt><dd>{formatDateTime(wo.completed_at)}</dd>
            <dt>Description</dt><dd>{wo.description || <span className="muted">—</span>}</dd>
          </dl>
        </section>

        <section className="action-stack">
          {manager && actions.includes('assign') ? (
            <section className="card">
              <h2>Assign technician</h2>
              <div className="inline-form">
                <Field label="Technician" error={fieldError('technician_id')}>
                  <select value={techId} onChange={(e) => setTechId(e.target.value)}>
                    <option value="">Select technician…</option>
                    {(technicians.data?.items || []).map((t) => (
                      <option key={t.id} value={t.id}>{t.name}</option>
                    ))}
                  </select>
                </Field>
                <button type="button" className="btn" disabled={busy || !techId} onClick={assign}>Assign</button>
              </div>
            </section>
          ) : null}

          {manager && actions.includes('schedule') ? (
            <section className="card">
              <h2>Schedule</h2>
              <div className="inline-form">
                <Field label="Planned start" error={fieldError('scheduled_at')}>
                  <input type="datetime-local" value={scheduleAt || toLocalInput(wo.scheduled_at)} onChange={(e) => setScheduleAt(e.target.value)} />
                </Field>
                <button type="button" className="btn" disabled={busy} onClick={schedule}>Save schedule</button>
              </div>
            </section>
          ) : null}

          {actions.some((a) => a in ACTION_LABELS) ? (
            <section className="card">
              <h2>Job status</h2>
              <Field label="Note (optional)">
                <input value={note} onChange={(e) => setNote(e.target.value)} maxLength={300} placeholder="e.g. waiting for parts" />
              </Field>
              <div className="form-actions">
                {actions.filter((a) => a in ACTION_LABELS).map((a) => (
                  <button
                    key={a}
                    type="button"
                    className={a === 'cancel' ? 'btn btn-danger' : 'btn'}
                    disabled={busy}
                    onClick={() => change(a)}
                  >
                    {ACTION_LABELS[a]}
                  </button>
                ))}
              </div>
            </section>
          ) : null}

          {actions.includes('parts') ? (
            <section className="card">
              <h2>Record parts used</h2>
              <form className="inline-form" onSubmit={recordParts}>
                <Field label="Part" error={fieldError('part_id')}>
                  <select value={usage.part_id} onChange={(e) => setUsage({ ...usage, part_id: e.target.value })} required>
                    <option value="">Select part…</option>
                    {(parts.data?.items || []).map((p) => (
                      <option key={p.id} value={p.id}>{p.name} ({p.stock_qty} in stock)</option>
                    ))}
                  </select>
                </Field>
                <Field label="Quantity" error={fieldError('quantity')}>
                  <input type="number" min="1" value={usage.quantity} onChange={(e) => setUsage({ ...usage, quantity: e.target.value })} />
                </Field>
                <button type="submit" className="btn" disabled={busy || !usage.part_id}>Record</button>
              </form>
            </section>
          ) : null}

          {actions.includes('complete') ? (
            <section className="card">
              <h2>Complete job</h2>
              <form onSubmit={complete}>
                <div className="form-grid">
                  <Field label="Summary" error={fieldError('summary')} wide>
                    <textarea required value={report.summary} onChange={(e) => setReport({ ...report, summary: e.target.value })} />
                  </Field>
                  <Field label="Findings" error={fieldError('findings')}>
                    <textarea value={report.findings} onChange={(e) => setReport({ ...report, findings: e.target.value })} />
                  </Field>
                  <Field label="Resolution" error={fieldError('resolution')}>
                    <textarea value={report.resolution} onChange={(e) => setReport({ ...report, resolution: e.target.value })} />
                  </Field>
                  <Field label="Labour (minutes)" error={fieldError('labor_minutes')}>
                    <input type="number" min="0" max="100000" value={report.labor_minutes} onChange={(e) => setReport({ ...report, labor_minutes: e.target.value })} />
                  </Field>
                </div>
                <div className="form-actions">
                  <button type="submit" className="btn" disabled={busy}>Submit report and complete</button>
                </div>
              </form>
            </section>
          ) : null}

          {existingReport ? (
            <section className="card report">
              <h2>Service report</h2>
              <p><strong>Summary:</strong> {existingReport.summary}</p>
              {existingReport.findings ? <p><strong>Findings:</strong> {existingReport.findings}</p> : null}
              {existingReport.resolution ? <p><strong>Resolution:</strong> {existingReport.resolution}</p> : null}
              <p className="muted">
                {existingReport.labor_minutes} min labour · submitted {formatDateTime(existingReport.submitted_at)}
              </p>
            </section>
          ) : null}
        </section>
      </div>

      <section className="card">
        <h2>Job history</h2>
        {events.length === 0 ? <p className="muted">No history yet.</p> : null}
        <ol className="timeline">
          {events.map((e) => (
            <li key={e.id}>
              <strong>{labelize(e.action)}</strong> — {e.detail}
              <div className="when">{e.actor_name} · {formatDateTime(e.created_at)}</div>
            </li>
          ))}
        </ol>
      </section>
    </>
  );
}
