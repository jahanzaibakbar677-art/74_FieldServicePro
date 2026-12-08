import { useState } from 'react';
import { api } from '../api/client.js';
import { useAuth } from '../auth/AuthContext.jsx';
import { Alert, EmptyState, Field, Loading, PageHeader, Pagination } from '../components/ui.jsx';
import { cleanParams, formatMoney } from '../lib/format.js';
import { useAsync } from '../lib/useAsync.js';
import { isManager } from '../lib/workflow.js';

const EMPTY_PART = { sku: '', name: '', unit: 'each', description: '', stock_qty: 0, reorder_level: 0, unit_cost_cents: 0 };

export default function PartsPage() {
  const { user } = useAuth();
  const manager = isManager(user.role);
  const [q, setQ] = useState('');
  const [lowOnly, setLowOnly] = useState(false);
  const [page, setPage] = useState(1);
  const [form, setForm] = useState(EMPTY_PART);
  const [costDollars, setCostDollars] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [fields, setFields] = useState({});

  const { data, error: loadError, loading, reload } = useAsync(
    () => api.parts(cleanParams({ q, page, page_size: 10, low_stock: lowOnly ? 'true' : '' })),
    [q, page, lowOnly],
  );

  async function onCreate(event) {
    event.preventDefault();
    setBusy(true);
    setError('');
    setNotice('');
    setFields({});
    try {
      await api.createPart({ ...form, stock_qty: Number(form.stock_qty), reorder_level: Number(form.reorder_level), unit_cost_cents: Math.round(Number(costDollars || 0) * 100) });
      setForm(EMPTY_PART);
      setCostDollars('');
      setNotice('Part added.');
      reload();
    } catch (err) {
      setError(err.message);
      setFields(err.fields || {});
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <PageHeader title="Inventory" actions={null}>
        {data ? `${data.total} parts tracked` : 'Stock levels and reorder points.'}
      </PageHeader>

      {manager ? (
        <form className="card" onSubmit={onCreate} noValidate>
          <h2>Add part</h2>
          <Alert>{error}</Alert>
          <Alert kind="success">{notice}</Alert>
          <div className="form-grid">
            <Field label="SKU" error={fields.sku}>
              <input required value={form.sku} onChange={(e) => setForm({ ...form, sku: e.target.value })} />
            </Field>
            <Field label="Name" error={fields.name}>
              <input required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            </Field>
            <Field label="Unit" error={fields.unit}>
              <input required value={form.unit} onChange={(e) => setForm({ ...form, unit: e.target.value })} />
            </Field>
            <Field label="Opening stock" error={fields.stock_qty}>
              <input type="number" min="0" value={form.stock_qty} onChange={(e) => setForm({ ...form, stock_qty: e.target.value })} />
            </Field>
            <Field label="Reorder level" error={fields.reorder_level}>
              <input type="number" min="0" value={form.reorder_level} onChange={(e) => setForm({ ...form, reorder_level: e.target.value })} />
            </Field>
            <Field label="Unit cost (USD)" error={fields.unit_cost_cents}>
              <input type="number" min="0" step="0.01" value={costDollars} onChange={(e) => setCostDollars(e.target.value)} />
            </Field>
          </div>
          <div className="form-actions">
            <button className="btn" type="submit" disabled={busy}>Add part</button>
          </div>
        </form>
      ) : null}

      <section className="card">
        <div className="inline-form">
          <Field label="Search">
            <input type="search" value={q} onChange={(e) => { setQ(e.target.value); setPage(1); }} placeholder="Name or SKU" />
          </Field>
          <label className="field" style={{ flex: '0 0 auto' }}>
            <span className="field-label">Stock view</span>
            <span>
              <input type="checkbox" checked={lowOnly} onChange={(e) => { setLowOnly(e.target.checked); setPage(1); }} /> Low stock only
            </span>
          </label>
        </div>
        <div style={{ height: '0.75rem' }} />
        <Alert>{loadError ? loadError.message : ''}</Alert>
        {loading && !data ? <Loading /> : null}
        {data && data.items.length === 0 ? <EmptyState>No parts match.</EmptyState> : null}
        {data && data.items.length > 0 ? (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>SKU</th>
                  <th>Part</th>
                  <th className="num">In stock</th>
                  <th className="num">Reorder at</th>
                  <th className="num">Unit cost</th>
                  <th>Adjust stock</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((p) => (
                  <tr key={p.id}>
                    <td>{p.sku}</td>
                    <td>
                      {p.name}
                      {p.low_stock ? <div className="flag">Low stock</div> : null}
                    </td>
                    <td className="num">{p.stock_qty} {p.unit}</td>
                    <td className="num">{p.reorder_level}</td>
                    <td className="num">{formatMoney(p.unit_cost_cents)}</td>
                    <td>{manager ? <AdjustForm part={p} onDone={reload} /> : <span className="muted">—</span>}</td>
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

// AdjustForm records a restock (positive) or correction (negative) for one part.
function AdjustForm({ part, onDone }) {
  const [delta, setDelta] = useState('');
  const [reason, setReason] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function onSubmit(event) {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api.adjustPart(part.id, Number(delta), reason);
      setDelta('');
      setReason('');
      onDone();
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="inline-form" onSubmit={onSubmit}>
      <input type="number" aria-label={`Change in stock for ${part.name}`} placeholder="+/- qty" value={delta} onChange={(e) => setDelta(e.target.value)} required />
      <input aria-label={`Reason for ${part.name}`} placeholder="Reason" value={reason} onChange={(e) => setReason(e.target.value)} required />
      <button type="submit" className="btn btn-small" disabled={busy || !delta}>Apply</button>
      {error ? <span className="field-error">{error}</span> : null}
    </form>
  );
}
