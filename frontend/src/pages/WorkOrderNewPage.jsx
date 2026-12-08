import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { api } from '../api/client.js';
import { Alert, Field, PageHeader } from '../components/ui.jsx';
import { fromLocalInput } from '../lib/format.js';
import { PRIORITY_LABELS, WORK_TYPE_LABELS } from '../lib/workflow.js';

const EMPTY = {
  title: '',
  description: '',
  customer_id: '',
  location_id: '',
  equipment_id: '',
  type: 'repair',
  priority: 'medium',
  deadline: '',
  technician_id: '',
  scheduled: '',
};

export default function WorkOrderNewPage() {
  const navigate = useNavigate();
  const [form, setForm] = useState(EMPTY);
  const [customers, setCustomers] = useState([]);
  const [locations, setLocations] = useState([]);
  const [equipment, setEquipment] = useState([]);
  const [technicians, setTechnicians] = useState([]);
  const [error, setError] = useState('');
  const [fields, setFields] = useState({});
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.customers({ page_size: 100 }).then((r) => setCustomers(r.items)).catch((e) => setError(e.message));
    api.users({ role: 'technician', active: 'true', page_size: 100 }).then((r) => setTechnicians(r.items)).catch(() => {});
  }, []);

  useEffect(() => {
    setLocations([]);
    if (!form.customer_id) return;
    api.locations(form.customer_id).then(setLocations).catch((e) => setError(e.message));
  }, [form.customer_id]);

  useEffect(() => {
    setEquipment([]);
    if (!form.location_id) return;
    api.equipment({ location_id: form.location_id, page_size: 100 }).then((r) => setEquipment(r.items)).catch(() => {});
  }, [form.location_id]);

  function set(field, value) {
    setForm((f) => {
      const next = { ...f, [field]: value };
      if (field === 'customer_id') Object.assign(next, { location_id: '', equipment_id: '' });
      if (field === 'location_id') next.equipment_id = '';
      if (field === 'technician_id' && !value) next.scheduled = '';
      return next;
    });
  }

  async function onSubmit(event) {
    event.preventDefault();
    setError('');
    setFields({});
    setBusy(true);
    const body = {
      title: form.title,
      description: form.description,
      customer_id: Number(form.customer_id),
      location_id: Number(form.location_id),
      type: form.type,
      priority: form.priority,
    };
    if (form.equipment_id) body.equipment_id = Number(form.equipment_id);
    if (form.deadline) body.deadline_at = fromLocalInput(form.deadline);
    if (form.technician_id) body.technician_id = Number(form.technician_id);
    if (form.technician_id && form.scheduled) body.scheduled_at = fromLocalInput(form.scheduled);
    try {
      const created = await api.createWorkOrder(body);
      navigate(`/work-orders/${created.id}`, { replace: true });
    } catch (err) {
      setError(err.message);
      setFields(err.fields || {});
    } finally {
      setBusy(false);
    }
  }

  const fieldError = (name) => fields[name];

  return (
    <>
      <PageHeader title="New work order" actions={null}>
        Raise a job against a customer&apos;s equipment. You can assign and schedule it straight away.
      </PageHeader>
      <form className="card" onSubmit={onSubmit} noValidate>
        <Alert>{error}</Alert>
        <div className="form-grid">
          <Field label="Title" error={fieldError('title')} wide>
            <input value={form.title} onChange={(e) => set('title', e.target.value)} maxLength={150} required />
          </Field>
          <Field label="Description" error={fieldError('description')} wide>
            <textarea value={form.description} onChange={(e) => set('description', e.target.value)} />
          </Field>
          <Field label="Customer" error={fieldError('customer_id')}>
            <select value={form.customer_id} onChange={(e) => set('customer_id', e.target.value)} required>
              <option value="">Select customer…</option>
              {customers.map((c) => (
                <option key={c.id} value={c.id}>{c.name}</option>
              ))}
            </select>
          </Field>
          <Field label="Location" error={fieldError('location_id')}>
            <select value={form.location_id} onChange={(e) => set('location_id', e.target.value)} required disabled={!form.customer_id}>
              <option value="">Select location…</option>
              {locations.map((l) => (
                <option key={l.id} value={l.id}>{l.name} – {l.city}</option>
              ))}
            </select>
          </Field>
          <Field label="Equipment (optional)" error={fieldError('equipment_id')}>
            <select value={form.equipment_id} onChange={(e) => set('equipment_id', e.target.value)} disabled={!form.location_id}>
              <option value="">No specific equipment</option>
              {equipment.map((eq) => (
                <option key={eq.id} value={eq.id}>{eq.name} ({eq.serial_number})</option>
              ))}
            </select>
          </Field>
          <Field label="Type" error={fieldError('type')}>
            <select value={form.type} onChange={(e) => set('type', e.target.value)}>
              {Object.entries(WORK_TYPE_LABELS).map(([v, l]) => (
                <option key={v} value={v}>{l}</option>
              ))}
            </select>
          </Field>
          <Field label="Priority" error={fieldError('priority')}>
            <select value={form.priority} onChange={(e) => set('priority', e.target.value)}>
              {Object.entries(PRIORITY_LABELS).map(([v, l]) => (
                <option key={v} value={v}>{l}</option>
              ))}
            </select>
          </Field>
          <Field label="Deadline" error={fieldError('deadline_at')}>
            <input type="datetime-local" value={form.deadline} onChange={(e) => set('deadline', e.target.value)} />
          </Field>
          <Field label="Technician (optional)" error={fieldError('technician_id')}>
            <select value={form.technician_id} onChange={(e) => set('technician_id', e.target.value)}>
              <option value="">Leave unassigned</option>
              {technicians.map((t) => (
                <option key={t.id} value={t.id}>{t.name}</option>
              ))}
            </select>
          </Field>
          <Field label="Scheduled start" error={fieldError('scheduled_at')}>
            <input
              type="datetime-local"
              value={form.scheduled}
              onChange={(e) => set('scheduled', e.target.value)}
              disabled={!form.technician_id}
            />
          </Field>
        </div>
        <div className="form-actions">
          <button type="button" className="btn btn-ghost" onClick={() => navigate('/work-orders')}>Cancel</button>
          <button type="submit" className="btn" disabled={busy}>{busy ? 'Creating…' : 'Create work order'}</button>
        </div>
      </form>
    </>
  );
}
