import { Link } from 'react-router-dom';
import { api } from '../api/client.js';
import { useAuth } from '../auth/AuthContext.jsx';
import { Alert, EmptyState, Loading, PageHeader, StatCard } from '../components/ui.jsx';
import { useAsync } from '../lib/useAsync.js';
import { ALL_STATUSES, isManager, PRIORITY_LABELS, STATUS_LABELS } from '../lib/workflow.js';

export default function DashboardPage() {
  const { user } = useAuth();
  const { data: stats, error, loading } = useAsync(() => api.stats(), []);

  if (loading) return <Loading />;
  if (error) return <Alert>{error.message}</Alert>;

  const byStatus = stats.by_status || {};
  const maxStatus = Math.max(1, ...ALL_STATUSES.map((s) => byStatus[s] || 0));

  return (
    <>
      <PageHeader
        title={isManager(user.role) ? 'Operations dashboard' : 'My jobs'}
        actions={isManager(user.role) ? <Link className="btn" to="/work-orders/new">New work order</Link> : null}
      >
        {isManager(user.role) ? 'Portfolio-wide view of open work.' : 'Your assigned jobs at a glance.'}
      </PageHeader>

      <section className="stats" aria-label="Summary">
        <StatCard label="Open jobs" value={stats.open} />
        <StatCard label="Overdue" value={stats.overdue} tone={stats.overdue > 0 ? 'danger' : 'neutral'} />
        <StatCard label="Unassigned" value={stats.unassigned} tone={stats.unassigned > 0 ? 'warn' : 'neutral'} />
        <StatCard label="Completed" value={byStatus.completed || 0} tone="ok" />
      </section>

      <div className="grid-2">
        <section className="card">
          <h2>Jobs by status</h2>
          {ALL_STATUSES.map((s) => (
            <div className="bar-row" key={s}>
              <span>{STATUS_LABELS[s]}</span>
              <div className="bar-track">
                <div className="bar-fill" style={{ width: `${((byStatus[s] || 0) / maxStatus) * 100}%` }} />
              </div>
              <span className="num">{byStatus[s] || 0}</span>
            </div>
          ))}
        </section>

        <section className="card">
          <h2>By priority</h2>
          <ul className="timeline">
            {Object.keys(PRIORITY_LABELS).map((p) => (
              <li key={p}>
                {PRIORITY_LABELS[p]}: <strong>{(stats.by_priority || {})[p] || 0}</strong>
              </li>
            ))}
          </ul>
        </section>
      </div>

      {isManager(user.role) ? (
        <section className="card">
          <h2>Technician workload</h2>
          {stats.technicians?.length ? (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Technician</th>
                    <th className="num">Open jobs</th>
                  </tr>
                </thead>
                <tbody>
                  {stats.technicians.map((t) => (
                    <tr key={t.technician_id}>
                      <td>{t.name}</td>
                      <td className="num">{t.open}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <EmptyState>No technicians have open jobs.</EmptyState>
          )}
        </section>
      ) : null}
    </>
  );
}
