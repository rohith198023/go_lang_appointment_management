import fs from 'node:fs'
import path from 'node:path'
import dotenv from 'dotenv'
import { Pool } from 'pg'

dotenv.config({ path: path.resolve(process.cwd(), '../.env') })

export const API_BASE = 'http://127.0.0.1:5678/api/v1'
export const SCREENSHOT_DIR = path.resolve(process.cwd(), 'e2e/screenshots')

export function ensureScreenshotDir() {
  fs.mkdirSync(SCREENSHOT_DIR, { recursive: true })
}

let sharedPool: Pool | null = null

export function getDbPool(): Pool {
  if (!sharedPool) {
    const dsn = process.env.MIGRATE_DSN || process.env.DSN || process.env.dns || process.env.DATABASE_URL
    if (!dsn) {
      throw new Error('DSN / MIGRATE_DSN / DATABASE_URL is not set in ../.env')
    }
    const useSsl = dsn.includes('sslmode=require') || dsn.includes('supabase.com')
    sharedPool = new Pool({
      connectionString: dsn.replace(/[?&]sslmode=require/, ''),
      ssl: useSsl ? { rejectUnauthorized: false } : undefined,
      max: 5,
    })
  }
  return sharedPool
}

export async function closeDbPool() {
  if (sharedPool) {
    await sharedPool.end()
    sharedPool = null
  }
}

export interface ApiResult<T = any> {
  status: number
  data: T
}

export async function apiJson<T = any>(
  endpoint: string,
  options: {
    method?: string
    token?: string
    orgId?: number
    body?: unknown
  } = {},
): Promise<ApiResult<T>> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
  }
  if (options.token) {
    headers['Authorization'] = `Bearer ${options.token}`
  }
  if (options.orgId) {
    headers['X-Organization-ID'] = String(options.orgId)
  }
  const res = await fetch(`${API_BASE}${endpoint}`, {
    method: options.method || 'GET',
    headers,
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
  })
  const text = await res.text()
  let data: any = null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = { raw: text }
  }
  return { status: res.status, data }
}

/**
 * Returns YYYY-MM-DD for the next occurrence of targetDay (0=Sun..6=Sat), at least minDaysAhead days from today.
 */
export function getFutureWeekdayDate(targetDay: number, minDaysAhead = 2): string {
  const d = new Date()
  d.setHours(12, 0, 0, 0)
  d.setDate(d.getDate() + minDaysAhead)
  while (d.getDay() !== targetDay) {
    d.setDate(d.getDate() + 1)
  }
  return d.toISOString().slice(0, 10)
}

export function getTodayDate(): string {
  return new Date().toISOString().slice(0, 10)
}

export function getYesterdayDate(): string {
  const d = new Date()
  d.setDate(d.getDate() - 1)
  return d.toISOString().slice(0, 10)
}

export interface TestEnv {
  tag: string
  password: string
  orgA: {
    id: number
    name: string
    slug: string
    branch1Id: number
    branch1Name: string
    branch2Id: number
    branch2Name: string
    owner: { email: string; token: string; userId: number }
    doctor1: { email: string; token: string; userId: number; doctorId: number; name: string }
    doctor2: { email: string; token: string; userId: number; doctorId: number; name: string }
    receptionist: { email: string; token: string; userId: number }
  }
  orgB: {
    id: number
    name: string
    slug: string
    branch1Id: number
    branch1Name: string
    owner: { email: string; token: string; userId: number }
    doctor1: { email: string; token: string; userId: number; doctorId: number; name: string }
    patientB: { email: string; token: string; userId: number; name: string }
  }
  patient1: { email: string; token: string; userId: number; name: string }
  patient2: { email: string; token: string; userId: number; name: string }
}

export async function seedIsolatedTestEnv(): Promise<TestEnv> {
  const tag = `e2e_${Date.now()}`
  const password = 'Password123!'

  // 1. Register Org A
  const regA = await apiJson('/organizations/register', {
    method: 'POST',
    body: {
      organization_name: `E2E Hospital Alpha ${tag}`,
      slug: `alpha-${tag}`,
      timezone: 'UTC',
      branch_name: 'Alpha Main Branch',
      branch_address: '100 Alpha Way',
      owner_name: 'Alpha Owner',
      owner_email: `alpha.owner.${tag}@carequeue.test`,
      owner_phone: '555-0100',
      owner_password: password,
    },
  })
  if (regA.status !== 201) {
    throw new Error(`Failed to register Org A: ${regA.status} ${JSON.stringify(regA.data)}`)
  }
  const orgAId = regA.data.organization.id
  const branchA1 = regA.data.branch
  const orgAOwnerId = regA.data.owner.id
  const ownerALogin = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `alpha.owner.${tag}@carequeue.test`, password },
  })
  if (ownerALogin.status !== 200) throw new Error(`ownerALogin failed: ${JSON.stringify(ownerALogin.data)}`)
  const orgAOwnerToken = ownerALogin.data.token

  // Create Branch A2
  const brA2Res = await apiJson('/org/branches', {
    method: 'POST',
    token: orgAOwnerToken,
    orgId: orgAId,
    body: { name: 'Alpha West Wing', address: '200 West Ave' },
  })
  if (brA2Res.status !== 201) {
    throw new Error(`Failed to create Branch A2: ${brA2Res.status} ${JSON.stringify(brA2Res.data)}`)
  }
  const branchA2 = brA2Res.data.branch

  // Add Doctor 1 (assigned to Branch A1), Doctor 2 (assigned to Branch A2), Receptionist A
  const doc1Add = await apiJson('/org/members', {
    method: 'POST',
    token: orgAOwnerToken,
    orgId: orgAId,
    body: {
      name: `Dr. Alpha One ${tag}`,
      email: `doc1.${tag}@carequeue.test`,
      phone: '555-0101',
      password,
      role: 'doctor',
      branch_id: branchA1.id,
      specialization: 'Cardiology',
      slot_duration_minutes: 30,
    },
  })
  if (doc1Add.status !== 201) throw new Error(`doc1Add failed: ${JSON.stringify(doc1Add.data)}`)

  const doc2Add = await apiJson('/org/members', {
    method: 'POST',
    token: orgAOwnerToken,
    orgId: orgAId,
    body: {
      name: `Dr. Alpha Two ${tag}`,
      email: `doc2.${tag}@carequeue.test`,
      phone: '555-0102',
      password,
      role: 'doctor',
      branch_id: branchA2.id,
      specialization: 'Dermatology',
      slot_duration_minutes: 30,
    },
  })
  if (doc2Add.status !== 201) throw new Error(`doc2Add failed: ${JSON.stringify(doc2Add.data)}`)

  const recAdd = await apiJson('/org/members', {
    method: 'POST',
    token: orgAOwnerToken,
    orgId: orgAId,
    body: {
      name: `Recep Alpha ${tag}`,
      email: `recep.${tag}@carequeue.test`,
      phone: '555-0103',
      password,
      role: 'receptionist',
      branch_id: branchA1.id,
    },
  })
  if (recAdd.status !== 201) throw new Error(`recAdd failed: ${JSON.stringify(recAdd.data)}`)

  // Fetch org doctors to get OrgDoctor.id
  const docsARes = await apiJson('/org/doctors', { token: orgAOwnerToken, orgId: orgAId })
  const orgDoc1 = docsARes.data.doctors.find((d: any) => d.user?.email === `doc1.${tag}@carequeue.test`)
  const orgDoc2 = docsARes.data.doctors.find((d: any) => d.user?.email === `doc2.${tag}@carequeue.test`)

  // Login Doctor 1, Doctor 2, Receptionist
  const doc1Login = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `doc1.${tag}@carequeue.test`, password },
  })
  const doc2Login = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `doc2.${tag}@carequeue.test`, password },
  })
  const recLogin = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `recep.${tag}@carequeue.test`, password },
  })

  // 2. Register Org B
  const regB = await apiJson('/organizations/register', {
    method: 'POST',
    body: {
      organization_name: `E2E Clinic Beta ${tag}`,
      slug: `beta-${tag}`,
      timezone: 'UTC',
      branch_name: 'Beta Central Branch',
      branch_address: '900 Beta Blvd',
      owner_name: 'Beta Owner',
      owner_email: `beta.owner.${tag}@carequeue.test`,
      owner_phone: '555-0200',
      owner_password: password,
    },
  })
  if (regB.status !== 201) {
    throw new Error(`Failed to register Org B: ${regB.status} ${JSON.stringify(regB.data)}`)
  }
  const orgBId = regB.data.organization.id
  const branchB1 = regB.data.branch
  const orgBOwnerId = regB.data.owner.id
  const ownerBLogin = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `beta.owner.${tag}@carequeue.test`, password },
  })
  if (ownerBLogin.status !== 200) throw new Error(`ownerBLogin failed: ${JSON.stringify(ownerBLogin.data)}`)
  const orgBOwnerToken = ownerBLogin.data.token

  await apiJson('/org/members', {
    method: 'POST',
    token: orgBOwnerToken,
    orgId: orgBId,
    body: {
      name: `Dr. Beta One ${tag}`,
      email: `docb.${tag}@carequeue.test`,
      phone: '555-0201',
      password,
      role: 'doctor',
      branch_id: branchB1.id,
      specialization: 'Pediatrics',
      slot_duration_minutes: 30,
    },
  })
  const docsBRes = await apiJson('/org/doctors', { token: orgBOwnerToken, orgId: orgBId })
  const orgDocB1 = docsBRes.data.doctors[0]
  const docBLogin = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `docb.${tag}@carequeue.test`, password },
  })

  // Register Patient 1 in Org A (will join Org B too for multi-org tests)
  const pat1Reg = await apiJson('/auth/register', {
    method: 'POST',
    body: {
      name: `Patient One ${tag}`,
      email: `pat1.${tag}@carequeue.test`,
      phone: '555-0301',
      password,
      confirm_password: password,
      organization_id: orgAId,
    },
  })
  if (pat1Reg.status !== 201) throw new Error(`pat1Reg failed: ${JSON.stringify(pat1Reg.data)}`)
  const pat1Login = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `pat1.${tag}@carequeue.test`, password },
  })
  if (pat1Login.status !== 200) throw new Error(`pat1Login failed: ${JSON.stringify(pat1Login.data)}`)
  const pat1Token = pat1Login.data.token

  // Join Org B as Patient 1
  const joinB = await apiJson('/org/join-patient', {
    method: 'POST',
    token: pat1Token,
    body: { organization_id: orgBId },
  })
  if (joinB.status !== 200 && joinB.status !== 201) {
    throw new Error(`pat1 join Org B failed: ${joinB.status} ${JSON.stringify(joinB.data)}`)
  }

  // Register Patient 2 in Org A (for concurrency/double-booking tests)
  const pat2Reg = await apiJson('/auth/register', {
    method: 'POST',
    body: {
      name: `Patient Two ${tag}`,
      email: `pat2.${tag}@carequeue.test`,
      phone: '555-0302',
      password,
      confirm_password: password,
      organization_id: orgAId,
    },
  })
  if (pat2Reg.status !== 201) throw new Error(`pat2Reg failed: ${JSON.stringify(pat2Reg.data)}`)
  const pat2Login = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `pat2.${tag}@carequeue.test`, password },
  })
  if (pat2Login.status !== 200) throw new Error(`pat2Login failed: ${JSON.stringify(pat2Login.data)}`)

  // Register Patient B in Org B only (for cross-tenant isolation)
  const patBReg = await apiJson('/auth/register', {
    method: 'POST',
    body: {
      name: `Patient Beta ${tag}`,
      email: `patb.${tag}@carequeue.test`,
      phone: '555-0303',
      password,
      confirm_password: password,
      organization_id: orgBId,
    },
  })
  if (patBReg.status !== 201) throw new Error(`patBReg failed: ${JSON.stringify(patBReg.data)}`)
  const patBLogin = await apiJson('/auth/login', {
    method: 'POST',
    body: { email: `patb.${tag}@carequeue.test`, password },
  })
  if (patBLogin.status !== 200) throw new Error(`patBLogin failed: ${JSON.stringify(patBLogin.data)}`)

  return {
    tag,
    password,
    orgA: {
      id: orgAId,
      name: `E2E Hospital Alpha ${tag}`,
      slug: `alpha-${tag}`,
      branch1Id: branchA1.id,
      branch1Name: branchA1.name,
      branch2Id: branchA2.id,
      branch2Name: branchA2.name,
      owner: { email: `alpha.owner.${tag}@carequeue.test`, token: orgAOwnerToken, userId: orgAOwnerId },
      doctor1: {
        email: `doc1.${tag}@carequeue.test`,
        token: doc1Login.data.token,
        userId: doc1Login.data.user.id,
        doctorId: orgDoc1.id,
        name: `Dr. Alpha One ${tag}`,
      },
      doctor2: {
        email: `doc2.${tag}@carequeue.test`,
        token: doc2Login.data.token,
        userId: doc2Login.data.user.id,
        doctorId: orgDoc2.id,
        name: `Dr. Alpha Two ${tag}`,
      },
      receptionist: {
        email: `recep.${tag}@carequeue.test`,
        token: recLogin.data.token,
        userId: recLogin.data.user.id,
      },
    },
    orgB: {
      id: orgBId,
      name: `E2E Clinic Beta ${tag}`,
      slug: `beta-${tag}`,
      branch1Id: branchB1.id,
      branch1Name: branchB1.name,
      owner: { email: `beta.owner.${tag}@carequeue.test`, token: orgBOwnerToken, userId: orgBOwnerId },
      doctor1: {
        email: `docb.${tag}@carequeue.test`,
        token: docBLogin.data.token,
        userId: docBLogin.data.user.id,
        doctorId: orgDocB1.id,
        name: `Dr. Beta One ${tag}`,
      },
      patientB: {
        email: `patb.${tag}@carequeue.test`,
        token: patBLogin.data.token,
        userId: patBLogin.data.user.id,
        name: `Patient Beta ${tag}`,
      },
    },
    patient1: {
      email: `pat1.${tag}@carequeue.test`,
      token: pat1Token,
      userId: pat1Login.data.user.id,
      name: `Patient One ${tag}`,
    },
    patient2: {
      email: `pat2.${tag}@carequeue.test`,
      token: pat2Login.data.token,
      userId: pat2Login.data.user.id,
      name: `Patient Two ${tag}`,
    },
  }
}
