import { Navigate, NavLink, Route, Routes } from 'react-router-dom';
import { useMe } from '../auth/queryHooks';
import { AdminAnnouncementsPage } from './AdminAnnouncementsPage';
import { AdminAuditPage } from './AdminAuditPage';
import { AdminOverviewPage } from './AdminOverviewPage';
import { AdminOwnerSettingsPage } from './AdminOwnerSettingsPage';
import { AdminReportsPage } from './AdminReportsPage';
import { AdminUsersPage } from './AdminUsersPage';
import { Seo } from '../seo/Seo';
import { NOINDEX_NOFOLLOW_ROBOTS } from '../seo/robots';

const sections = [
  { to: '/admin', label: 'Overview', end: true },
  { to: '/admin/reports', label: 'Reports' },
  { to: '/admin/users', label: 'Users' },
  { to: '/admin/announcements', label: 'Announcements' },
  { to: '/admin/audit', label: 'Audit' },
  { to: '/admin/owner-settings', label: 'Owner Settings', ownerOnly: true },
];

export function AdminShell() {
  const me = useMe();
  const isOwner = me.data?.role === 'owner';

  return (
    <div className="admin-shell">
      <Seo
        title="Admin | QuackTrack"
        description="QuackTrack moderation and administration dashboard."
        robots={NOINDEX_NOFOLLOW_ROBOTS}
        type="website"
      />
      <aside className="admin-rail" aria-label="Admin sections">
        <div className="admin-rail-title">Admin</div>
        <nav>
          {sections
            .filter((section) => !section.ownerOnly || isOwner)
            .map((section) => (
              <NavLink
                key={section.to}
                to={section.to}
                end={section.end}
                className={({ isActive }) => `admin-rail-link${isActive ? ' admin-rail-link-active' : ''}`}
              >
                {section.label}
              </NavLink>
            ))}
        </nav>
      </aside>
      <main className="admin-main">
        <Routes>
          <Route index element={<AdminOverviewPage />} />
          <Route path="reports" element={<AdminReportsPage />} />
          <Route path="users" element={<AdminUsersPage />} />
          <Route path="announcements" element={<AdminAnnouncementsPage />} />
          <Route path="audit" element={<AdminAuditPage />} />
          <Route path="owner-settings" element={isOwner ? <AdminOwnerSettingsPage /> : <Navigate to="/admin" replace />} />
          <Route path="*" element={<Navigate to="/admin" replace />} />
        </Routes>
      </main>
    </div>
  );
}
