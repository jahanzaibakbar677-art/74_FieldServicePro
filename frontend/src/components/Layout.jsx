import { NavLink, Outlet } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext.jsx';
import { isManager, ROLES } from '../lib/workflow.js';

const ROLE_LABELS = {
  [ROLES.ADMIN]: 'Administrator',
  [ROLES.DISPATCHER]: 'Dispatcher',
  [ROLES.TECHNICIAN]: 'Technician',
};

export default function Layout() {
  const { user, signOut } = useAuth();
  const links = [
    { to: '/', label: 'Dashboard', end: true },
    { to: '/work-orders', label: user.role === ROLES.TECHNICIAN ? 'My jobs' : 'Work orders' },
    { to: '/customers', label: 'Customers', hidden: user.role === ROLES.TECHNICIAN },
    { to: '/parts', label: 'Inventory' },
    { to: '/users', label: 'Users', hidden: user.role !== ROLES.ADMIN },
  ].filter((l) => !l.hidden);

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="brand">FieldServicePro</div>
        <nav className="main-nav" aria-label="Main">
          {links.map((l) => (
            <NavLink key={l.to} to={l.to} end={l.end} className={({ isActive }) => (isActive ? 'nav-link active' : 'nav-link')}>
              {l.label}
            </NavLink>
          ))}
        </nav>
        <div className="userbox">
          <span className="user-name">{user.name}</span>
          <span className="user-role">{ROLE_LABELS[user.role]}</span>
          <button type="button" className="btn btn-ghost" onClick={signOut}>
            Sign out
          </button>
        </div>
      </header>
      <main className="content">
        <Outlet />
      </main>
      {isManager(user.role) ? null : <p className="footnote">Technician view: you see only jobs assigned to you.</p>}
    </div>
  );
}
