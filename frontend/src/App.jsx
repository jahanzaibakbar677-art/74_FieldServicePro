import { Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './auth/AuthContext.jsx';
import Layout from './components/Layout.jsx';
import { Loading, EmptyState } from './components/ui.jsx';
import { isManager, ROLES } from './lib/workflow.js';
import LoginPage from './pages/LoginPage.jsx';
import DashboardPage from './pages/DashboardPage.jsx';
import WorkOrdersPage from './pages/WorkOrdersPage.jsx';
import WorkOrderNewPage from './pages/WorkOrderNewPage.jsx';
import WorkOrderDetailPage from './pages/WorkOrderDetailPage.jsx';
import CustomersPage from './pages/CustomersPage.jsx';
import CustomerDetailPage from './pages/CustomerDetailPage.jsx';
import EquipmentDetailPage from './pages/EquipmentDetailPage.jsx';
import PartsPage from './pages/PartsPage.jsx';
import UsersPage from './pages/UsersPage.jsx';

// RequireAuth sends signed-out visitors to the login page.
function RequireAuth({ children }) {
  const { user, loading } = useAuth();
  if (loading) return <Loading label="Restoring your session…" />;
  if (!user) return <Navigate to="/login" replace />;
  return children;
}

// RequireRole hides a page from roles that may not use it.
function RequireRole({ allow, children }) {
  const { user } = useAuth();
  if (!allow(user)) {
    return (
      <div className="card">
        <EmptyState>You do not have permission to view this page.</EmptyState>
      </div>
    );
  }
  return children;
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route
        element={
          <RequireAuth>
            <Layout />
          </RequireAuth>
        }
      >
        <Route index element={<DashboardPage />} />
        <Route path="work-orders" element={<WorkOrdersPage />} />
        <Route
          path="work-orders/new"
          element={
            <RequireRole allow={(u) => isManager(u.role)}>
              <WorkOrderNewPage />
            </RequireRole>
          }
        />
        <Route path="work-orders/:id" element={<WorkOrderDetailPage />} />
        <Route
          path="customers"
          element={
            <RequireRole allow={(u) => u.role !== ROLES.TECHNICIAN}>
              <CustomersPage />
            </RequireRole>
          }
        />
        <Route
          path="customers/:id"
          element={
            <RequireRole allow={(u) => u.role !== ROLES.TECHNICIAN}>
              <CustomerDetailPage />
            </RequireRole>
          }
        />
        <Route
          path="equipment/:id"
          element={
            <RequireRole allow={(u) => u.role !== ROLES.TECHNICIAN}>
              <EquipmentDetailPage />
            </RequireRole>
          }
        />
        <Route path="parts" element={<PartsPage />} />
        <Route
          path="users"
          element={
            <RequireRole allow={(u) => u.role === ROLES.ADMIN}>
              <UsersPage />
            </RequireRole>
          }
        />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
