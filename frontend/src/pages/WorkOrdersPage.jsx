import { useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api/client.js';
import { useAuth } from '../auth/AuthContext.jsx';
import { Alert, EmptyState, Field, Loading, PageHeader, Pagination, PriorityBadge, StatusBadge } from '../components/ui.jsx';
import { cleanParams, formatDateTime } from '../lib/format.js';
import { useAsync } from '../lib/useAsync.js';
import { ALL_STATUSES, isManager, PRIORITY_LABELS, STATUS_LABELS } from '../lib/workflow.js';

const PAGE_SIZE = 10;

export default function WorkOrdersPage() {
  const { user } = useAuth();
  const [filters, setFilters] = useState({ q: '', status: '', priority: '' });
  const [page, setPage] = useState(1);

  const { data, error, loading } = useAsync(
    () => api.workOrders(cleanParams({ ...filters, page, page_size: PAGE_SIZE })),
    [filters.q, filters.status, filters.priority, page],
  );

  function update(field, value) {
    setFilters((f) => ({ ...f, [field]: value }));
    setPage(1);
  }

  return (
    <>
      <PageHeader
        title={user.role === 'technician' ? 'My jobs' : 'Work orders'}
        actions={isManager(user.role) ? <Link className="btn" to="/work-orders/new">New work order</Link> : null}
      >
        {data ? `${data.total} matching jobs` : 'Search, filter and open jobs.'}
      </PageHeader>

      <section className="card">
        <div className="form-grid">
          <Field label="Search">
            <input type="search" placeholder="Number, title or customer" value={filters.q} onChange={(e) => update('q', e.target.value)} />
          </Field>
          <Field label="Status">
            <select value={filters.status} onChange={(e) => update('status', e.target.value)}>
              <option value="">All statuses</option>
              {ALL_STATUSES.map((s) => (
                <option key={s} value={s}>{STATUS_LABELS[s]}</option>
              ))}
            </select>
          </Field>
          <Field label="Priority">
            <select value={filters.priority} onChange={(e) => update('priority', e.target.value)}>
              <option value="">All priorities</option>
              {Object.entries(PRIORITY_LABELS).map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </select>
          </Field>
        </div>
      </section>

      <section className="card">
        {error ? <Alert>{error.message}</Alert> : null}
        {loading && !data ? <Loading /> : null}
        {data && data.items.length === 0 ? <EmptyState>No work orders match these filters.</EmptyState> : null}
        {data && data.items.length > 0 ? (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Number</th>
                  <th>Job</th>
                  <th>Status</th>
                  <th>Priority</th>
                  <th>Technician</th>
                  <th>Scheduled</th>
                  <th>Deadline</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((wo) => (
                  <tr key={wo.id} className={wo.overdue ? 'overdue' : undefined}>
                    <td><Link to={`/work-orders/${wo.id}`}>{wo.number}</Link></td>
                    <td>
                      <strong>{wo.title}</strong>
                      <div className="muted">{wo.customer_name} · {wo.location_name}</div>
                    </td>
                    <td><StatusBadge status={wo.status} /></td>
                    <td><PriorityBadge priority={wo.priority} /></td>
                    <td>{wo.technician_name || <span className="muted">Unassigned</span>}</td>
                    <td>{formatDateTime(wo.scheduled_at)}</td>
                    <td>
                      {formatDateTime(wo.deadline_at)}
                      {wo.overdue ? <div className="flag">Overdue</div> : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : null}
        {data ? <Pagination page={data.page} pageSize={data.page_size} total={data.total} onChange={setPage} /> : null}
      </section>
    </>
  );
}
