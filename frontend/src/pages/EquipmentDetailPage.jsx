import { Link, useParams } from 'react-router-dom';
import { api } from '../api/client.js';
import { Alert, EmptyState, Loading, PageHeader, PriorityBadge, StatusBadge } from '../components/ui.jsx';
import { formatDate, formatDateTime } from '../lib/format.js';
import { useAsync } from '../lib/useAsync.js';

export default function EquipmentDetailPage() {
  const { id } = useParams();
  const { data, error, loading } = useAsync(async () => {
    const [equipment, history] = await Promise.all([
      api.equipmentItem(id),
      api.equipmentHistory(id, { page_size: 50 }),
    ]);
    return { equipment, history };
  }, [id]);

  if (loading) return <Loading />;
  if (error) return <Alert>{error.message}</Alert>;

  const { equipment: eq, history } = data;

  return (
    <>
      <PageHeader
        title={eq.name}
        actions={eq.customer_id ? <Link className="btn btn-ghost" to={`/customers/${eq.customer_id}`}>← {eq.customer_name}</Link> : null}
      >
        {eq.equipment_type} · S/N {eq.serial_number}
      </PageHeader>

      <div className="grid-2">
        <section className="card">
          <h2>Asset</h2>
          <dl className="kv">
            <dt>Manufacturer</dt><dd>{eq.manufacturer || '—'}</dd>
            <dt>Model</dt><dd>{eq.model || '—'}</dd>
            <dt>Location</dt><dd>{eq.location_name}</dd>
            <dt>Installed</dt><dd>{formatDate(eq.installed_on)}</dd>
            <dt>Notes</dt><dd>{eq.notes || '—'}</dd>
          </dl>
        </section>

        <section className="card">
          <h2>Maintenance history</h2>
          {history.items.length === 0 ? <EmptyState>No work orders recorded for this equipment yet.</EmptyState> : null}
          <ul className="timeline">
            {history.items.map((wo) => (
              <li key={wo.id}>
                <Link to={`/work-orders/${wo.id}`}>{wo.number}</Link> · {wo.title}{' '}
                <StatusBadge status={wo.status} /> <PriorityBadge priority={wo.priority} />
                <div className="when">
                  {wo.technician_name || 'Unassigned'} · {formatDateTime(wo.completed_at || wo.scheduled_at || wo.created_at)}
                </div>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </>
  );
}
