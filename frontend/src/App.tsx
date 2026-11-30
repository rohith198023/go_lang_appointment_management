import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { ProtectedPatientRoute, ProtectedRoute, PublicOnlyRoute } from './components/ProtectedRoute'
import { AuthProvider, useAuth } from './contexts/AuthContext'
import { ThemeProvider } from './contexts/ThemeContext'
import { ToastProvider } from './contexts/ToastContext'
import { AppShell } from './layouts/AppShell'
import { LoginPage } from './pages/auth/LoginPage'
import { NoOrganizationPage } from './pages/auth/NoOrganizationPage'
import { OrganizationSelectorPage } from './pages/auth/OrganizationSelectorPage'
import { RegisterOrgPage } from './pages/auth/RegisterOrgPage'
import { SignupPage } from './pages/auth/SignupPage'
import { FrontDeskPage } from './pages/desk/FrontDeskPage'
import { DoctorWorkspacePage } from './pages/doctor/DoctorWorkspacePage'
import { OrgAuditLogsPage } from './pages/org/OrgAuditLogsPage'
import { OrgBranchesPage } from './pages/org/OrgBranchesPage'
import { OrgOverviewPage } from './pages/org/OrgOverviewPage'
import { OrgSchedulesPage } from './pages/org/OrgSchedulesPage'
import { OrgStaffPage } from './pages/org/OrgStaffPage'
import { PatientWorkspacePage } from './pages/patient/PatientWorkspacePage'
import { PlatformOverviewPage } from './pages/platform/PlatformOverviewPage'
import { ProfilePage } from './pages/ProfilePage'

function OrgScopedPatientWorkspace() {
  const { activeOrgId } = useAuth()
  return <PatientWorkspacePage key={activeOrgId || 'no-org'} />
}

export function App() {
  return (
    <ThemeProvider>
      <ToastProvider>
        <AuthProvider>
          <BrowserRouter>
            <Routes>
              <Route element={<PublicOnlyRoute />}>
                <Route path="/login" element={<LoginPage />} />
                <Route path="/signup" element={<SignupPage />} />
                <Route path="/register-organization" element={<RegisterOrgPage />} />
              </Route>

              {/* Multi-Org Selection & Join States (Authenticated) */}
              <Route element={<ProtectedRoute />}>
                <Route path="/select-organization" element={<OrganizationSelectorPage />} />
                <Route path="/no-organization" element={<NoOrganizationPage />} />
              </Route>

              {/* Platform Super Admin */}
              <Route element={<ProtectedRoute requireSuperAdmin />}>
                <Route element={<AppShell />}>
                  <Route path="/platform" element={<PlatformOverviewPage />} />
                </Route>
              </Route>

              {/* Organization Owner & Admin */}
              <Route element={<ProtectedRoute allowedRoles={['org_owner', 'org_admin']} />}>
                <Route element={<AppShell />}>
                  <Route path="/org" element={<OrgOverviewPage />} />
                  <Route path="/org/staff" element={<OrgStaffPage />} />
                  <Route path="/org/schedules" element={<OrgSchedulesPage />} />
                  <Route path="/org/branches" element={<OrgBranchesPage />} />
                  <Route path="/org/audit-logs" element={<OrgAuditLogsPage />} />
                </Route>
              </Route>

              {/* Front Desk / Receptionist */}
              <Route element={<ProtectedRoute allowedRoles={['receptionist', 'org_owner', 'org_admin']} />}>
                <Route element={<AppShell />}>
                  <Route path="/desk" element={<FrontDeskPage />} />
                </Route>
              </Route>

              {/* Doctor Portal */}
              <Route element={<ProtectedRoute allowedRoles={['doctor']} />}>
                <Route element={<AppShell />}>
                  <Route path="/doctor" element={<DoctorWorkspacePage />} />
                </Route>
              </Route>

              {/* Patient Portal */}
              <Route element={<ProtectedPatientRoute />}>
                <Route element={<AppShell />}>
                  <Route path="/patient" element={<OrgScopedPatientWorkspace />} />
                </Route>
              </Route>

              {/* Shared Authenticated Profile */}
              <Route element={<ProtectedRoute />}>
                <Route element={<AppShell />}>
                  <Route path="/profile" element={<ProfilePage />} />
                </Route>
              </Route>

              <Route path="*" element={<Navigate to="/login" replace />} />
            </Routes>
          </BrowserRouter>
        </AuthProvider>
      </ToastProvider>
    </ThemeProvider>
  )
}

export default App
