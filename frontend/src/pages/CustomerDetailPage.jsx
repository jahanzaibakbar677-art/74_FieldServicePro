import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '../api/client.js';
import { useAuth } from '../auth/AuthContext.jsx';
import { Alert, EmptyState, Field, Loading, PageHeader } from '../components/ui.jsx';
import { useAsync } from '../lib/useAsync.js';
import { isManager } from '../lib/workflow.js';

const EMPTY_LOCATION = { name: '', address: '', city: '', postal_code: '', notes: '' };
const EMPTY_EQUIPMENT = {
  location_id: '', name: '', equipment_type: '', manufacturer: '', model: '', serial_number: '', installed_on: '', notes: '',
};

export default function CustomerDetailPage() {
  const { id } = useParams();
  const { user } = useAuth();
  const manager = isManager(user.role);

  const { data, error, loading, reload } = useAsync(async () => {
    const [customer, locations, equipment] = await Promise.all([
      api.customer(id),
      api.locations(id),
      api.equipment({ customer_id: id, page_size: 100 }),
    ]);
    return { customer, locations, equipment: equipment.items };
  }, [id]);

  const [locForm, setLocForm] = useState(EMPTY_LOCATION);
  const [eqForm, setEqForm] = useState(EMPTY_EQUIPMENT);
  const [fields, setFields] = useState({});
  const [error2, setError2] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  if (loading) return <Loading />;
  if (error) return <Alert>{error.message}</Alert>;

  const { customer, locations, equipment } = data;

  async function submit(action, reset, message) {
    setBusy(true);
    setError2('');
    setNotice('');
    setFields({});
    try {
      await action();
      reset();
      setNotice(message);
      reload();
    } catch (err) {
      setError2(err.message);
      setFields(err.fields || {});
    } finally {
      setBusy(false);
    }
  }

  const onAddLocation = (event) => {
    event.preventDefault();
    submit(() => api.createLocation(id, locForm), () => setLocForm(EMPTY_LOCATION), 'Location added.');
  };

  const onAddEquipment = (event) => {
    event.preventDefault();
    const body = { ...eqForm, location_id: Number(eqForm.location_id) };
    submit(() => api.createEquipment(body), () => setEqForm(EMPTY_EQUIPMENT), 'Equipment registered.');
  };

  return (
    <>
      <PageHeader title={customer.name} actions={<Link className="btn btn-ghost" to="/customers">← Customers</Link>}>
        {customer.email || 'No email'} · {customer.phone || 'No phone'}
      </PageHeader>

      <Alert>{error2}</Alert>
      <Alert kind="success">{notice}</Alert>

      <section className="card">
        <h2>Service locations</h2>
        {locations.length === 0 ? <EmptyState>No locations yet.</EmptyState> : null}
        <div className="grid-2">
          {locations.map((loc) => (
            <article className="card" key={loc.id}>
              <h2>{loc.name}</h2>
              <p className="muted">{loc.address}, {loc.city} {loc.postal_code}</p>
              <ul className="timeline">
                {equipment.filter((e) => e.location_id === loc.id).map((e) => (
                  <li key={e.id}>
                    <Link to={`/equipment/${e.id}`}>{e.name}</Link>
                    <div className="when">{e.equipment_type} · {e.manufacturer} {e.model} · S/N {e.serial_number}</div>
                  </li>
                ))}
                {equipment.every((e) => e.location_id !== loc.id) ? <li className="muted">No equipment registered.</li> : null}
              </ul>
            </article>
          ))}
        </div>
      </section>

      {manager ? (
        <div className="grid-2">
          <form className="card" onSubmit={onAddLocation} noValidate>
            <h2>Add location</h2>
            <div className="form-grid">
              <Field label="Site name" error={fields.name}>
                <input required value={locForm.name} onChange={(e) => setLocForm({ ...locForm, name: e.target.value })} />
              </Field>
              <Field label="Address" error={fields.address}>
                <input required value={locForm.address} onChange={(e) => setLocForm({ ...locForm, address: e.target.value })} />
              </Field>
              <Field label="City" error={fields.city}>
                <input required value={locForm.city} onChange={(e) => setLocForm({ ...locForm, city: e.target.value })} />
              </Field>
              <Field label="Postal code" error={fields.postal_code}>
                <input value={locForm.postal_code} onChange={(e) => setLocForm({ ...locForm, postal_code: e.target.value })} />
              </Field>
            </div>
            <div className="form-actions">
              <button className="btn" type="submit" disabled={busy}>Add location</button>
            </div>
          </form>

          <form className="card" onSubmit={onAddEquipment} noValidate>
            <h2>Register equipment</h2>
            <div className="form-grid">
              <Field label="Location" error={fields.location_id} wide>
                <select required value={eqForm.location_id} onChange={(e) => setEqForm({ ...eqForm, location_id: e.target.value })}>
                  <option value="">Select location…</option>
                  {locations.map((l) => (
                    <option key={l.id} value={l.id}>{l.name}</option>
                  ))}
                </select>
              </Field>
              <Field label="Name" error={fields.name}>
                <input required value={eqForm.name} onChange={(e) => setEqForm({ ...eqForm, name: e.target.value })} />
              </Field>
              <Field label="Type" error={fields.equipment_type}>
                <input required value={eqForm.equipment_type} onChange={(e) => setEqForm({ ...eqForm, equipment_type: e.target.value })} />
              </Field>
              <Field label="Manufacturer" error={fields.manufacturer}>
                <input value={eqForm.manufacturer} onChange={(e) => setEqForm({ ...eqForm, manufacturer: e.target.value })} />
              </Field>
              <Field label="Model" error={fields.model}>
                <input value={eqForm.model} onChange={(e) => setEqForm({ ...eqForm, model: e.target.value })} />
              </Field>
              <Field label="Serial number" error={fields.serial_number}>
                <input required value={eqForm.serial_number} onChange={(e) => setEqForm({ ...eqForm, serial_number: e.target.value })} />
              </Field>
              <Field label="Installed on" error={fields.installed_on}>
                <input type="date" value={eqForm.installed_on} onChange={(e) => setEqForm({ ...eqForm, installed_on: e.target.value })} />
              </Field>
            </div>
            <div className="form-actions">
              <button className="btn" type="submit" disabled={busy || locations.length === 0}>Register equipment</button>
            </div>
          </form>
        </div>
      ) : null}
    </>
  );
}
