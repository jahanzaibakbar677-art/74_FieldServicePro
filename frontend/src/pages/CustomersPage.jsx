import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { api } from '../api/client.js';
import { useAuth } from '../auth/AuthContext.jsx';
import { Alert, EmptyState, Field, Loading, PageHeader, Pagination } from '../components/ui.jsx';
import { cleanParams } from '../lib/format.js';
import { useAsync } from '../lib/useAsync.js';
import { isManager } from '../lib/workflow.js';

const EMPTY = { name: '', email: '', phone: '', notes: '' };

export default function CustomersPage() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const [q, setQ] = useState('');
  const [page, setPage] = useState(1);
  const [form, setForm] = useState(EMPTY);
  const [fields, setFields] = useState({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const { data, error: loadError, loading, reload } = useAsync(
    () => api.customers(cleanParams({ q, page, page_size: 10 })),
    [q, page],
  );

  async function onCreate(event) {
    event.preventDefault();
    setBusy(true);
    setError('');
    setFields({});
    try {
      const created = await api.createCustomer(form);
      setForm(EMPTY);
      navigate(`/customers/${created.id}`);
    } catch (err) {
      setError(err.message);
      setFields(err.fields || {});
      reload();
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <PageHeader title="Customers">
        {data ? `${data.total} customers` : 'Client accounts and their sites.'}
      </PageHeader>

      {isManager(user.role) ? (
        <form className="card" onSubmit={onCreate} noValidate>
          <h2>Add customer</h2>
          <Alert>{error}</Alert>
          <div className="form-grid">
            <Field label="Name" error={fields.name}>
              <input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required />
            </Field>
            <Field label="Email" error={fields.email}>
              <input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
            </Field>
            <Field label="Phone" error={fields.phone}>
              <input value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} />
            </Field>
            <Field label="Notes" error={fields.notes} wide>
              <textarea value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} />
            </Field>
          </div>
          <div className="form-actions">
            <button className="btn" type="submit" disabled={busy}>{busy ? 'Saving…' : 'Add customer'}</button>
          </div>
        </form>
      ) : null}

      <section className="card">
        <Field label="Search customers">
          <input type="search" value={q} onChange={(e) => { setQ(e.target.value); setPage(1); }} placeholder="Name, email or phone" />
        </Field>
        <div style={{ height: '0.75rem' }} />
        <Alert>{loadError ? loadError.message : ''}</Alert>
        {loading && !data ? <Loading /> : null}
        {data && data.items.length === 0 ? <EmptyState>No customers found.</EmptyState> : null}
        {data && data.items.length > 0 ? (
          <div className="table-wrap">
            <table>
              <thead>
                <tr><th>Name</th><th>Email</th><th>Phone</th></tr>
              </thead>
              <tbody>
                {data.items.map((c) => (
                  <tr key={c.id}>
                    <td><Link to={`/customers/${c.id}`}>{c.name}</Link></td>
                    <td>{c.email || '—'}</td>
                    <td>{c.phone || '—'}</td>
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
