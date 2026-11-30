import {
  Activity,
  Bell,
  CalendarClock,
  ClipboardList,
  FileText,
  Globe,
  LayoutDashboard,
  ListOrdered,
  LogOut,
  Menu,
  Moon,
  PlusCircle,
  Settings,
  Shield,
  Stethoscope,
  Sun,
  User,
  Users,
  X,
} from 'lucide-react'
import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { OrganizationSwitcher } from '../components/OrganizationSwitcher'
import { Badge } from '../components/ui/Badge'
import { useAuth } from '../contexts/AuthContext'
import { useTheme } from '../contexts/ThemeContext'
import { clinicalApi } from '../services/apiServices'
import type { NotificationItem, OrgRole } from '../types'
import { formatDateTime } from '../utils/format'

interface NavItem {
  to: string
  label: string
  icon: ReactNode
  end?: boolean
}

function getNavItems(role: OrgRole | null, isSuperAdmin: boolean): NavItem[] {
  const items: NavItem[] = []
  if (isSuperAdmin) {
    items.push({
      to: '/platform',
      label: 'Platform Admin',
      icon: <Globe className="h-4 w-4" />,
      end: true,
    })
  }
  switch (role) {
    case 'org_owner':
    case 'org_admin':
      items.push(
        { to: '/org', label: 'Organization', icon: <LayoutDashboard className="h-4 w-4" />, end: true },
        { to: '/org/staff', label: 'Staff & Doctors', icon: <Users className="h-4 w-4" /> },
        { to: '/org/schedules', label: 'Schedules & Leave', icon: <CalendarClock className="h-4 w-4" /> },
        { to: '/org/branches', label: 'Branches & Policy', icon: <Settings className="h-4 w-4" /> },
        { to: '/org/audit-logs', label: 'Audit Logs', icon: <FileText className="h-4 w-4" /> },
        { to: '/desk', label: 'Front Desk & Queue', icon: <ListOrdered className="h-4 w-4" /> },
      )
      break
    case 'receptionist':
      items.push({
        to: '/desk',
        label: 'Front Desk & Queue',
        icon: <ClipboardList className="h-4 w-4" />,
        end: true,
      })
      break
    case 'doctor':
      items.push({
        to: '/doctor',
        label: 'Doctor Workspace',
        icon: <Stethoscope className="h-4 w-4" />,
        end: true,
      })
      break
    case 'patient':
      items.push(
        { to: '/patient', label: 'Care Portal', icon: <CalendarClock className="h-4 w-4" />, end: true },
        { to: '/no-organization', label: 'Join Organization', icon: <PlusCircle className="h-4 w-4" /> },
      )
      break
  }
  items.push({ to: '/profile', label: 'My Profile', icon: <User className="h-4 w-4" /> })
  return items
}

export function AppShell() {
  const { user, activeOrgId, activeMembership, effectiveRole, logout } = useAuth()
  const { theme, toggleTheme } = useTheme()
  const navigate = useNavigate()
  const location = useLocation()
  const [mobileOpen, setMobileOpen] = useState(false)
  const [notifOpen, setNotifOpen] = useState(false)
  const [notifications, setNotifications] = useState<NotificationItem[]>([])

  const loadNotifications = useCallback(async () => {
    if (!activeOrgId) {
      setNotifications([])
      return
    }
    try {
      const res = await clinicalApi.listNotifications()
      setNotifications(res.notifications || [])
    } catch {
      setNotifications([])
    }
  }, [activeOrgId])

  useEffect(() => {
    setNotifications([])
    loadNotifications()
  }, [loadNotifications])

  if (!user) return null
  const navItems = getNavItems(effectiveRole, user.is_super_admin)
  const unreadCount = notifications.filter((n) => !n.read_at).length

  const currentTitle =
    navItems.find((item) =>
      item.end ? location.pathname === item.to : location.pathname.startsWith(item.to),
    )?.label || 'Workspace'

  const handleMarkRead = async (id: number) => {
    try {
      await clinicalApi.markNotificationRead(id)
      setNotifications((prev) =>
        prev.map((n) => (n.id === id ? { ...n, read_at: new Date().toISOString() } : n)),
      )
    } catch {
      // ignore
    }
  }

  const handleLogout = async () => {
    await logout()
    navigate('/login', { replace: true })
  }

  const sidebarContent = (
    <div className="flex h-full flex-col">
      <div className="flex h-14 items-center justify-between border-b border-[var(--border-default)] px-4">
        <div className="flex items-center gap-2.5">
          <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-[var(--accent-primary)] text-white">
            <Activity className="h-3.5 w-3.5" />
          </div>
          <span className="text-sm font-semibold tracking-tight text-[var(--text-primary)]">
            CareQueue
          </span>
        </div>
        <button
          type="button"
          onClick={() => setMobileOpen(false)}
          aria-label="Close navigation"
          className="rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] lg:hidden"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <OrganizationSwitcher />

      <nav aria-label="Primary" className="flex-1 space-y-1 overflow-y-auto p-3">
        {navItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.end}
            onClick={() => setMobileOpen(false)}
            className={({ isActive }) =>
              `flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors ${
                isActive
                  ? 'bg-[var(--accent-soft)] text-[var(--accent-text)]'
                  : 'text-[var(--text-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]'
              }`
            }
          >
            {item.icon}
            <span>{item.label}</span>
          </NavLink>
        ))}
      </nav>

      <div className="border-t border-[var(--border-default)] p-3">
        <div className="mb-2 flex items-center justify-between gap-2 rounded-lg bg-[var(--bg-subtle)] px-3 py-2">
          <div className="min-w-0">
            <p className="truncate text-xs font-medium text-[var(--text-primary)]">{user.name}</p>
            <p className="truncate text-[11px] text-[var(--text-muted)]">{user.email}</p>
          </div>
          {user.is_super_admin ? (
            <Shield className="h-3.5 w-3.5 shrink-0 text-[var(--accent-text)]" />
          ) : (
            activeMembership && <Badge variant="info">{activeMembership.role}</Badge>
          )}
        </div>
        <button
          type="button"
          onClick={handleLogout}
          className="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium text-[var(--text-secondary)] transition-colors hover:bg-rose-50 hover:text-rose-700 dark:hover:bg-rose-950/40 dark:hover:text-rose-300"
        >
          <LogOut className="h-4 w-4" />
          <span>Sign out</span>
        </button>
      </div>
    </div>
  )

  return (
    <div className="flex min-h-screen bg-[var(--bg-canvas)]">
      <aside className="hidden w-64 shrink-0 border-r border-[var(--border-default)] bg-[var(--bg-surface)] lg:block">
        <div className="sticky top-0 h-screen">{sidebarContent}</div>
      </aside>

      {mobileOpen && (
        <div
          className="fixed inset-0 z-40 flex bg-black/40 lg:hidden"
          onClick={() => setMobileOpen(false)}
        >
          <aside
            className="h-full w-64 border-r border-[var(--border-default)] bg-[var(--bg-surface)]"
            onClick={(e) => e.stopPropagation()}
          >
            {sidebarContent}
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-14 items-center justify-between border-b border-[var(--border-default)] bg-[var(--bg-surface)]/90 px-4 backdrop-blur-sm sm:px-6">
          <div className="flex items-center gap-3">
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              aria-label="Open navigation"
              className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-subtle)] lg:hidden"
            >
              <Menu className="h-5 w-5" />
            </button>
            <div className="flex items-center gap-2 text-sm">
              {activeMembership?.organization && (
                <>
                  <span className="hidden text-[var(--text-muted)] sm:inline">
                    {activeMembership.organization.name}
                  </span>
                  <span className="hidden text-[var(--text-muted)] sm:inline">/</span>
                </>
              )}
              <h1 className="font-semibold text-[var(--text-primary)]">{currentTitle}</h1>
            </div>
          </div>

          <div className="relative flex items-center gap-2">
            {activeOrgId && (
              <button
                type="button"
                onClick={() => {
                  setNotifOpen((p) => !p)
                  if (!notifOpen) loadNotifications()
                }}
                aria-label="Notifications"
                className="relative flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-default)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
              >
                <Bell className="h-4 w-4" />
                {unreadCount > 0 && (
                  <span className="absolute -right-1 -top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-[var(--accent-primary)] px-1 text-[10px] font-semibold text-white">
                    {unreadCount}
                  </span>
                )}
              </button>
            )}

            <button
              type="button"
              onClick={toggleTheme}
              aria-label="Toggle color theme"
              className="flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-default)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
            >
              {theme === 'light' ? <Moon className="h-4 w-4" /> : <Sun className="h-4 w-4" />}
            </button>

            {notifOpen && (
              <div className="absolute right-0 top-10 z-50 w-80 rounded-xl border border-[var(--border-default)] bg-[var(--bg-surface)] shadow-[var(--shadow-md)]">
                <div className="flex items-center justify-between border-b border-[var(--border-default)] px-4 py-2.5">
                  <span className="text-xs font-semibold text-[var(--text-primary)]">
                    Notifications
                  </span>
                  <button
                    type="button"
                    onClick={() => setNotifOpen(false)}
                    className="text-xs text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                  >
                    Close
                  </button>
                </div>
                <div className="max-h-72 divide-y divide-[var(--border-default)] overflow-y-auto">
                  {notifications.length === 0 ? (
                    <p className="p-4 text-center text-xs text-[var(--text-muted)]">
                      No notifications yet
                    </p>
                  ) : (
                    notifications.map((n) => (
                      <div
                        key={n.id}
                        className={`p-3 text-xs ${!n.read_at ? 'bg-[var(--accent-soft)]/40' : ''}`}
                      >
                        <div className="flex items-start justify-between gap-2">
                          <p className="font-medium text-[var(--text-primary)]">{n.title}</p>
                          {!n.read_at && (
                            <button
                              type="button"
                              onClick={() => handleMarkRead(n.id)}
                              className="shrink-0 text-[11px] font-medium text-[var(--accent-text)] hover:underline"
                            >
                              Mark read
                            </button>
                          )}
                        </div>
                        <p className="mt-0.5 text-[var(--text-secondary)]">{n.message}</p>
                        <p className="mt-1 text-[10px] text-[var(--text-muted)]">
                          {formatDateTime(n.created_at)}
                        </p>
                      </div>
                    ))
                  )}
                </div>
              </div>
            )}
          </div>
        </header>

        <main className="mx-auto w-full max-w-6xl flex-1 p-4 sm:p-6">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
