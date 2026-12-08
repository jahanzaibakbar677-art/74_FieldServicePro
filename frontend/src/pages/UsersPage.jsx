import { useState } from 'react';
import { api } from '../api/client.js';
import { Alert, Field, Loading, PageHeader } from '../components/ui.jsx';
import { useAsync } from '../lib/useAsync.js';
import { ROLES } from '../lib/workflow.js';

const ROLE_OPTIONS = [
  [ROLES.ADMIN, 'Administrator'],
  [ROLES.DISPATCHER, 'Dispatcher'],
  [ROLES.TECHNICIAN, 'Technician'],
];

const EMPTY = { name: '', email: '', phone: '', role: ROLES.TECHNICIAN, password: '' };

export default function UsersPage() {
  const { data, error, loading, reload } = useAsync(() => api.users({ page_size: 100 }), []);
  const [form, setForm] = useState(EMPTY);
  const [fields, setFields] = useState({});
  const [notice, setNotice] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);

  async function onCreate(event) {
    event.preventDefault();
    setBusy(true);
    setProblem('');
    setNotice('');
    setFields({});
    try {
      await api.createUser(form);
      setForm(EMPTY);
      setNotice('Account created. Share the initial password securely.');
      reload();
    } catch (err) {
      setProblem(err.message);
      setFields(err.fields || {});
    } finally {
      setBusy(false);
    }
  }

  async function save(user, changes) {
    setProblem('');
    setNotice('');
    try {
      await api.updateUser(user.id, { name: user.name, email: user.email, phone: user.phone, role: user.role, active: user.active, password: '', ...changes });
      setNotice(`${user.name} updated.`);
      reload();
    } catch (err) {
      setProblem(err.message);
    }
  }

  if (loading) return <Loading />;
  if (error) return <Alert>{error.message}</Alert>;

  return (
    <>
      <PageHeader title="Users">Manage staff accounts and their roles.</PageHeader>

      <form className="card" onSubmit={onCreate} noValidate>
        <h2>Add user</h2>
        <Alert>{problem}</Alert>
        <Alert kind="success">{notice}</Alert>
        <div className="form-grid">
          <Field label="Name" error={fields.name}>
            <input required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
          </Field>
          <Field label="Email" error={fields.email}>
            <input type="email" required value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
          </Field>
          <Field label="Phone" error={fields.phone}>
            <input value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} />
          </Field>
          <Field label="Role" error={fields.role}>
            <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}>
              {ROLE_OPTIONS.map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </select>
          </Field>
          <Field label="Initial password" error={fields.password}>
            <input type="password" required minLength={8} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} />
          </Field>
        </div>
        <div className="form-actions">
          <button className="btn" type="submit" disabled={busy}>Create account</button>
        </div>
      </form>

      <section className="card">
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>Email</th>
                <th>Role</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((u) => (
                <tr key={u.id}>
                  <td>{u.name}</td>
                  <td>{u.email}</td>
                  <td>
                    <select aria-label={`Role for ${u.name}`} value={u.role} onChange={(e) => save(u, { role: e.target.value })}>
                      {ROLE_OPTIONS.map(([value, label]) => (
                        <option key={value} value={value}>{label}</option>
                      ))}
                    </select>
                  </td>
                  <td>
                    <button type="button" className={u.active ? 'btn btn-ghost btn-small' : 'btn btn-small'} onClick={() => save(u, { active: !u.active })}>
                      {u.active ? 'Deactivate' : 'Activate'}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </>
  );
}
