const API_BASE = process.env.NEXT_PUBLIC_GOMARKET_API_URL ?? "http://localhost:8080";

let accessToken: string | null = null;
let csrfToken: string | null = null;
let refreshInFlight: Promise<boolean> | null = null;

export type ApiError = Error & { status: number; code?: string };
type ApiRequestOptions = RequestInit & {
  authenticated?: boolean;
  retryUnauthorized?: boolean;
  allowEmpty?: boolean;
};

export interface UserProfile {
  id: number;
  organization_id: number;
  email: string;
  status: "active" | "disabled" | "locked";
  roles: string[];
  created_at: string;
}
export interface ManagedUser extends UserProfile {
  warehouse_ids: number[];
  last_login_at: string | null;
}
export interface ManagedUserPage {
  items: ManagedUser[]; page: number; per_page: number; total_items: number; total_pages: number;
}
export interface ManagedRole { key: string; name: string; permissions: string[] }

export interface Category {
  id: number;
  parent_category_id: number | null;
  name: string;
  description: string | null;
  status: "active" | "archived";
  created_at: string;
  updated_at: string;
}

export interface Product {
  id: number;
  category_id: number;
  sku: string;
  name: string;
  description: string | null;
  unit_code: string;
  unit_price: string;
  currency_code: string;
  status: "active" | "archived";
  created_at: string;
  updated_at: string;
}

export interface ProductPage {
  items: Product[];
  page: number;
  per_page: number;
  total_items: number;
  total_pages: number;
}

export interface Warehouse { id: number; code: string; name: string }
export interface Supplier { id: number; code: string; name: string; contact_email: string | null; contact_phone: string | null; status: "active" | "archived" }
export interface InventoryBalance {
  warehouse_id: number; lot_id: number; product_id: number; sku: string; product_name: string;
  supplier_id: number; supplier_name: string; supplier_lot_code: string | null; expiry_date: string | null;
  quantity_on_hand: string; unit_code: string;
}
export interface InventoryMovement {
  id: number; transaction_id: number; type: "receipt" | "adjustment"; warehouse_id: number; lot_id: number;
  product_id: number; sku: string; product_name: string; supplier_name: string; supplier_lot_code: string | null;
  quantity_delta: string; reason: string | null; external_reference: string | null; actor_user_id: number; occurred_at: string;
}
export interface AuditEvent {
  id: number; actor_user_id: number | null; action: string; entity_type: string; entity_id: number | null;
  request_id: string | null; details: Record<string, unknown>; occurred_at: string;
}
export interface OperationResult { transaction_id: number; movement_id: number; idempotent_replay: boolean }

interface SessionResponse {
  access_token: string;
  token_type: "Bearer";
  expires_in: number;
  csrf_token: string;
}

export function setSession(session: SessionResponse): void {
  accessToken = session.access_token;
  csrfToken = session.csrf_token;
}

export function clearSession(): void {
  accessToken = null;
  csrfToken = null;
}

export async function login(email: string, password: string): Promise<void> {
  const session = await request<SessionResponse>("/api/v1/auth/login", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
  setSession(session);
}

export async function register(email: string, password: string): Promise<void> {
  await request<{ status: string }>("/api/v1/auth/register", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
}

export async function restoreSession(): Promise<boolean> {
  return refreshSession();
}

export async function logout(): Promise<void> {
  try {
    await request<void>("/api/v1/auth/logout", {
      method: "POST",
      headers: csrfHeaders(),
      retryUnauthorized: false,
      allowEmpty: true,
    });
  } finally {
    clearSession();
  }
}

export async function getProfile(): Promise<UserProfile> {
  return authenticatedRequest<UserProfile>("/api/v1/users/me");
}

export async function getCategories(): Promise<Category[]> {
  const result = await authenticatedRequest<{ items: Category[] }>("/api/v1/categories");
  return result.items;
}

export async function getProducts(params: {
  q?: string;
  categoryId?: number;
  page?: number;
  perPage?: number;
}): Promise<ProductPage> {
  const query = new URLSearchParams();
  if (params.q) query.set("q", params.q);
  if (params.categoryId) query.set("category_id", String(params.categoryId));
  query.set("page", String(params.page ?? 1));
  query.set("per_page", String(params.perPage ?? 20));
  query.set("sort", "name");
  query.set("direction", "asc");
  return authenticatedRequest<ProductPage>(`/api/v1/products?${query.toString()}`);
}

export async function getWarehouses(): Promise<Warehouse[]> {
  return (await authenticatedRequest<{ items: Warehouse[] }>("/api/v1/warehouses")).items;
}
export async function getSuppliers(): Promise<Supplier[]> {
  return (await authenticatedRequest<{ items: Supplier[] }>("/api/v1/suppliers")).items;
}
export async function createSupplier(input: { code: string; name: string; contact_email?: string; contact_phone?: string }): Promise<Supplier> {
  return authenticatedRequest<Supplier>("/api/v1/suppliers", { method: "POST", body: JSON.stringify(input) });
}
export async function getInventoryBalances(warehouseId: number): Promise<InventoryBalance[]> {
  const query = new URLSearchParams({ warehouse_id: String(warehouseId) });
  return (await authenticatedRequest<{ items: InventoryBalance[] }>(`/api/v1/inventory/balances?${query}`)).items;
}
export async function getInventoryMovements(warehouseId: number, limit = 100): Promise<InventoryMovement[]> {
  const query = new URLSearchParams({ warehouse_id: String(warehouseId), limit: String(limit) });
  return (await authenticatedRequest<{ items: InventoryMovement[] }>(`/api/v1/inventory/movements?${query}`)).items;
}
export async function getAuditEvents(params: { beforeId?: number; limit?: number; action?: string; entityType?: string; actorUserId?: number } = {}): Promise<AuditEvent[]> {
  const query = new URLSearchParams({ limit: String(params.limit ?? 50) });
  if (params.beforeId) query.set("before_id", String(params.beforeId));
  if (params.action) query.set("action", params.action);
  if (params.entityType) query.set("entity_type", params.entityType);
  if (params.actorUserId) query.set("actor_user_id", String(params.actorUserId));
  return (await authenticatedRequest<{ items: AuditEvent[] }>(`/api/v1/audit-events?${query}`)).items;
}
export async function getManagedUsers(params: { q?: string; status?: string; page?: number; perPage?: number } = {}): Promise<ManagedUserPage> {
  const query = new URLSearchParams({ page: String(params.page ?? 1), per_page: String(params.perPage ?? 20) });
  if (params.q) query.set("q", params.q);
  if (params.status) query.set("status", params.status);
  return authenticatedRequest<ManagedUserPage>(`/api/v1/admin/users?${query}`);
}
export async function getManagedRoles(): Promise<ManagedRole[]> {
  return (await authenticatedRequest<{ items: ManagedRole[] }>("/api/v1/admin/roles")).items;
}
export async function createManagedUser(input: { email: string; password: string; role_key: string; warehouse_ids?: number[] }): Promise<ManagedUser> {
  return authenticatedRequest<ManagedUser>("/api/v1/admin/users", { method: "POST", body: JSON.stringify(input) });
}
export async function replaceManagedUserRoles(userId: number, roleKeys: string[]): Promise<ManagedUser> {
  return authenticatedRequest<ManagedUser>(`/api/v1/admin/users/${userId}/roles`, { method: "PUT", body: JSON.stringify({ role_keys: roleKeys }) });
}
export async function replaceManagedUserAccess(userId: number, roleKeys: string[], warehouseIds: number[]): Promise<ManagedUser> {
  return authenticatedRequest<ManagedUser>(`/api/v1/admin/users/${userId}/access`, { method: "PUT", body: JSON.stringify({ role_keys: roleKeys, warehouse_ids: warehouseIds }) });
}
export async function replaceManagedUserScopes(userId: number, warehouseIds: number[]): Promise<ManagedUser> {
  return authenticatedRequest<ManagedUser>(`/api/v1/admin/users/${userId}/warehouse-scopes`, { method: "PUT", body: JSON.stringify({ warehouse_ids: warehouseIds }) });
}
export async function setManagedUserStatus(userId: number, status: "active" | "disabled"): Promise<ManagedUser> {
  return authenticatedRequest<ManagedUser>(`/api/v1/admin/users/${userId}`, { method: "PATCH", body: JSON.stringify({ status }) });
}
export async function receiveInventory(input: {
  warehouse_id: number; product_id: number; supplier_id: number; supplier_lot_code: string;
  expiry_date?: string; external_reference?: string; quantity: string;
}, idempotencyKey: string): Promise<OperationResult> {
  return authenticatedRequest<OperationResult>("/api/v1/inventory/receipts", {
    method: "POST", headers: { "Idempotency-Key": idempotencyKey }, body: JSON.stringify(input),
  });
}
export async function adjustInventory(input: {
  warehouse_id: number; lot_id: number; delta: string; reason: string;
}, idempotencyKey: string): Promise<OperationResult> {
  return authenticatedRequest<OperationResult>("/api/v1/inventory/adjustments", {
    method: "POST", headers: { "Idempotency-Key": idempotencyKey }, body: JSON.stringify(input),
  });
}

export interface ProductInput {
  category_id: number;
  sku: string;
  name: string;
  description: string;
  unit_code: string;
  unit_price: string;
}

export interface CategoryInput {
  name: string;
  description: string;
  parent_category_id: number | null;
}

export async function createProduct(input: ProductInput): Promise<Product> {
  return authenticatedRequest<Product>("/api/v1/products", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

export async function updateProduct(id: number, input: ProductInput): Promise<Product> {
  return authenticatedRequest<Product>(`/api/v1/products/${id}`, {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

export async function archiveProduct(id: number): Promise<void> {
  await authenticatedRequest<void>(`/api/v1/products/${id}/archive`, {
    method: "POST",
    allowEmpty: true,
  });
}

export async function createCategory(input: CategoryInput): Promise<Category> {
  return authenticatedRequest<Category>("/api/v1/categories", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

export async function updateCategory(id: number, input: CategoryInput): Promise<Category> {
  return authenticatedRequest<Category>(`/api/v1/categories/${id}`, {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

export async function archiveCategory(id: number): Promise<void> {
  await authenticatedRequest<void>(`/api/v1/categories/${id}/archive`, {
    method: "POST",
    allowEmpty: true,
  });
}

async function authenticatedRequest<T>(path: string, init: ApiRequestOptions = {}): Promise<T> {
  return request<T>(path, { ...init, authenticated: true });
}

async function request<T>(
  path: string,
  options: ApiRequestOptions = {},
): Promise<T> {
  const { authenticated, retryUnauthorized, allowEmpty, ...fetchOptions } = options;
  const headers = new Headers(options.headers);
  if (options.body !== undefined) headers.set("Content-Type", "application/json");
  if (authenticated && accessToken) headers.set("Authorization", `Bearer ${accessToken}`);

  const response = await fetch(`${API_BASE}${path}`, {
    ...fetchOptions,
    headers,
    credentials: "include",
    cache: "no-store",
  });

  if (response.status === 401 && authenticated && retryUnauthorized !== false) {
    const refreshed = await refreshSession();
    if (refreshed) return request<T>(path, { ...options, retryUnauthorized: false });
    clearSession();
    if (typeof window !== "undefined") window.dispatchEvent(new Event("gomarket:session-expired"));
  }

  if (!response.ok) throw await parseApiError(response);
  if (allowEmpty || response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

async function refreshSession(): Promise<boolean> {
  if (!refreshInFlight) {
    refreshInFlight = (async () => {
      const cookieToken = readCookie("gomarket_csrf");
      if (!cookieToken) return false;
      try {
        const response = await fetch(`${API_BASE}/api/v1/auth/refresh`, {
          method: "POST",
          headers: { "X-CSRF-Token": csrfToken ?? cookieToken },
          credentials: "include",
          cache: "no-store",
        });
        if (!response.ok) return false;
        setSession((await response.json()) as SessionResponse);
        return true;
      } catch {
        return false;
      }
    })().finally(() => {
      refreshInFlight = null;
    });
  }
  return refreshInFlight;
}

function csrfHeaders(): HeadersInit {
  const token = csrfToken ?? readCookie("gomarket_csrf");
  return token ? { "X-CSRF-Token": token } : {};
}

function readCookie(name: string): string | null {
  if (typeof document === "undefined") return null;
  const prefix = `${name}=`;
  const value = document.cookie.split(";").map((item) => item.trim()).find((item) => item.startsWith(prefix));
  return value ? decodeURIComponent(value.slice(prefix.length)) : null;
}

async function parseApiError(response: Response): Promise<ApiError> {
  let message = `Request failed (${response.status}).`;
  let code: string | undefined;
  try {
    const payload = (await response.json()) as { error?: { message?: string; code?: string } };
    message = payload.error?.message ?? message;
    code = payload.error?.code;
  } catch {
    // Keep the generic status message when a proxy returns non-JSON content.
  }
  return Object.assign(new Error(message), { status: response.status, code });
}
