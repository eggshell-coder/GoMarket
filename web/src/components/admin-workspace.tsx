"use client";

import { FormEvent, useEffect, useMemo, useRef, useState } from "react";
import {
  createManagedUser, getManagedRoles, getManagedUsers, getWarehouses,
  ManagedRole, ManagedUser, ManagedUserPage, replaceManagedUserAccess,
  setManagedUserStatus, Warehouse,
} from "@/lib/api";

type RoleKey = "normal_user" | "manager" | "admin";
const roleLabels: Record<RoleKey, string> = { normal_user: "Standard user", manager: "Manager", admin: "Administrator" };

export function AdminWorkspace({ currentUserId }: { currentUserId: number }) {
  const [page, setPage] = useState<ManagedUserPage | null>(null);
  const [roles, setRoles] = useState<ManagedRole[]>([]);
  const [warehouses, setWarehouses] = useState<Warehouse[]>([]);
  const [searchDraft, setSearchDraft] = useState("");
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [pageNumber, setPageNumber] = useState(1);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [editUser, setEditUser] = useState<ManagedUser | null>(null);
  const [createEmail, setCreateEmail] = useState("");
  const [createPassword, setCreatePassword] = useState("");
  const [createRole, setCreateRole] = useState<RoleKey>("normal_user");
  const [createScopes, setCreateScopes] = useState<number[]>([]);
  const [editRoles, setEditRoles] = useState<RoleKey[]>([]);
  const [editScopes, setEditScopes] = useState<number[]>([]);
  const requestVersion = useRef(0);
  const returnFocus = useRef<HTMLElement | null>(null);

  useEffect(() => {
    let current = true;
    Promise.all([getManagedRoles(), getWarehouses()])
      .then(([nextRoles, nextWarehouses]) => { if (current) { setRoles(nextRoles); setWarehouses(nextWarehouses); } })
      .catch((caught: unknown) => { if (current) setError(errorText(caught, "Could not load administrator options.")); });
    return () => { current = false; };
  }, []);

  useEffect(() => {
    let current = true;
    const version = ++requestVersion.current;
    const timer = window.setTimeout(() => {
      getManagedUsers({ q: search || undefined, status: statusFilter || undefined, page: pageNumber, perPage: 20 })
        .then((result) => { if (current && version === requestVersion.current) { setPage(result); setError(""); } })
        .catch((caught: unknown) => { if (current && version === requestVersion.current) setError(errorText(caught, "Could not load accounts.")); })
        .finally(() => { if (current && version === requestVersion.current) setLoading(false); });
    }, search ? 180 : 0);
    return () => { current = false; window.clearTimeout(timer); requestVersion.current += 1; };
  }, [search, statusFilter, pageNumber]);

  useEffect(() => {
    if (!createOpen && !editUser) { returnFocus.current?.focus(); returnFocus.current = null; }
  }, [createOpen, editUser]);

  const warehouseById = useMemo(() => new Map(warehouses.map((item) => [item.id, item])), [warehouses]);
  const displayedRoles = useMemo(() => roles.filter((role) => role.key in roleLabels), [roles]);

  function beginCreate() {
    returnFocus.current = document.activeElement as HTMLElement | null;
    setCreateEmail(""); setCreatePassword(""); setCreateRole("normal_user"); setCreateScopes([]); setError(""); setNotice(""); setCreateOpen(true);
  }
  function beginEdit(user: ManagedUser) {
    returnFocus.current = document.activeElement as HTMLElement | null;
    setEditUser(user); setEditRoles(user.roles.filter(isRoleKey)); setEditScopes(user.warehouse_ids); setError(""); setNotice("");
  }
  async function reloadUsers() {
    const result = await getManagedUsers({ q: search || undefined, status: statusFilter || undefined, page: pageNumber, perPage: 20 });
    setPage(result);
  }
  async function submitCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError("");
    try {
      await createManagedUser({ email: createEmail.trim(), password: createPassword, role_key: createRole, ...(createRole === "manager" ? { warehouse_ids: createScopes } : {}) });
      setCreateOpen(false); setNotice("Account created with its role and initial warehouse access.");
      void reloadUsers().catch(() => setError("Account was created, but the user list could not refresh."));
    } catch (caught) { setError(errorText(caught, "Could not create the account.")); }
    finally { setBusy(false); }
  }
  async function submitEdit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!editUser || !editRoles.length) return;
    setBusy(true); setError("");
    const target = editUser;
    const scopes = editRoles.includes("manager") ? editScopes : [];
    const accessChanged = !sameSet(target.roles, editRoles) || !sameSet(target.warehouse_ids.map(String), scopes.map(String));
    try {
      let updated = target;
      if (accessChanged) updated = await replaceManagedUserAccess(target.id, editRoles, scopes);
      setEditUser(null); setNotice("Role and warehouse access changes were saved and audited.");
      void reloadUsers().catch(() => setError("Changes were saved, but the user list could not refresh."));
      setPage((current) => current ? { ...current, items: current.items.map((item) => item.id === updated.id ? updated : item) } : current);
    } catch (caught) {
      setError(errorText(caught, "Could not save account access."));
      void reloadUsers().catch(() => undefined);
    } finally { setBusy(false); }
  }
  async function changeStatus(user: ManagedUser) {
    const next = user.status === "active" ? "disabled" : "active";
    if (next === "disabled" && !window.confirm(`Disable ${user.email}? Their refresh sessions will be revoked immediately.`)) return;
    setBusy(true); setError("");
    try {
      const updated = await setManagedUserStatus(user.id, next);
      setPage((current) => current ? { ...current, items: current.items.map((item) => item.id === updated.id ? updated : item) } : current);
      setNotice(next === "disabled" ? "Account disabled and sessions revoked." : "Account activated. Previous sessions remain revoked.");
    } catch (caught) { setError(errorText(caught, "Could not change account status.")); }
    finally { setBusy(false); }
  }
  function handleModalKeyDown(event: React.KeyboardEvent<HTMLDivElement>) {
    if (event.key === "Escape" && !busy) { setCreateOpen(false); setEditUser(null); return; }
    if (event.key !== "Tab") return;
    const dialog = (event.target as HTMLElement).closest<HTMLElement>('[role="dialog"]');
    if (!dialog) return;
    const controls = Array.from(dialog.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), [tabindex]:not([tabindex="-1"])'));
    if (!controls.length) return;
    if (event.shiftKey && document.activeElement === controls[0]) { event.preventDefault(); controls.at(-1)?.focus(); }
    else if (!event.shiftKey && document.activeElement === controls.at(-1)) { event.preventDefault(); controls[0].focus(); }
  }
  function toggleRole(key: RoleKey) { setEditRoles((current) => current.includes(key) ? current.filter((item) => item !== key) : [...current, key]); }
  function toggleCreateScope(id: number) { setCreateScopes((current) => current.includes(id) ? current.filter((item) => item !== id) : [...current, id]); }
  function toggleEditScope(id: number) { setEditScopes((current) => current.includes(id) ? current.filter((item) => item !== id) : [...current, id]); }

  return <div className="admin-workspace">
    <div className="page-heading admin-page-heading"><div><p className="eyebrow">ACCESS CONTROL</p><h1>Team & access</h1><p className="page-description">Manage account status, system roles, and warehouse access grants.</p></div><button className="button primary" onClick={beginCreate} disabled={busy}>＋ Add user</button></div>
    {notice && <div className="notice success admin-notice" role="status">✓ {notice}<button aria-label="Dismiss message" onClick={() => setNotice("")}>×</button></div>}
    {error && !createOpen && !editUser && <div className="notice error admin-notice" role="alert">! {error}<button aria-label="Dismiss message" onClick={() => setError("")}>×</button></div>}
    <section className="panel admin-panel">
      <div className="panel-heading"><div><h2>Organization accounts</h2><p>Passwords and tokens are never included in this list.</p></div><span className="inv-count">{page?.total_items ?? 0} accounts</span></div>
      <form className="admin-toolbar" onSubmit={(event) => { event.preventDefault(); setLoading(true); setPageNumber(1); setSearch(searchDraft.trim()); }}>
        <label className="search-field"><span aria-hidden="true">⌕</span><input aria-label="Search accounts by email prefix" value={searchDraft} onChange={(event) => { setSearchDraft(event.target.value); setSearch(event.target.value.trim()); setPageNumber(1); }} placeholder="Search email prefix" /></label>
        <label className="filter-field"><span className="filter-label">Status</span><select value={statusFilter} onChange={(event) => { setLoading(true); setPageNumber(1); setStatusFilter(event.target.value); }}><option value="">All statuses</option><option value="active">Active</option><option value="disabled">Disabled</option><option value="locked">Locked</option></select></label>
        <span className="admin-list-note">{loading ? "Updating…" : `Page ${page?.page ?? 1} of ${page?.total_pages ?? 0}`}</span>
      </form>
      {loading ? <div className="loading-state" role="status"><span className="spinner" />Loading accounts…</div> : !page?.items.length ? <div className="empty-state inv-empty"><span className="empty-icon">♙</span><h3>No accounts found</h3><p>Try another email or status filter, or create an account.</p><button className="button primary" onClick={beginCreate}>＋ Add user</button></div> : <>
        <div className="admin-user-list">{page.items.map((user) => <article className="admin-user-row" key={user.id}>
          <span className="admin-user-avatar">{user.email.slice(0, 1).toUpperCase()}</span>
          <div className="admin-user-identity"><strong>{user.email}{user.id === currentUserId && <small className="self-label">You</small>}</strong><small>Joined {new Intl.DateTimeFormat("en-BD", { dateStyle: "medium" }).format(new Date(user.created_at))}{user.last_login_at ? ` · Last sign-in ${new Intl.DateTimeFormat("en-BD", { dateStyle: "medium" }).format(new Date(user.last_login_at))}` : " · Never signed in"}</small><span className="admin-role-list">{user.roles.map((key) => <span key={key} className="admin-role-chip">{roleLabels[isRoleKey(key) ? key : "normal_user"]}</span>)}{user.roles.includes("manager") && <span className="admin-scope-summary">{user.warehouse_ids.length ? `${user.warehouse_ids.map((id) => warehouseById.get(id)?.code ?? `#${id}`).join(", ")}` : "No warehouse scope"}</span>}</span></div>
          <span className={`admin-status ${user.status}`}>{user.status}</span>
          <div className="admin-row-actions"><button className="button secondary" disabled={busy} onClick={() => beginEdit(user)}>Manage access</button><button className={`button secondary ${user.status === "active" ? "danger-text" : ""}`} disabled={busy || (user.id === currentUserId && user.status === "active" && user.roles.includes("admin"))} onClick={() => void changeStatus(user)}>{user.status === "active" ? "Disable" : "Activate"}</button></div>
        </article>)}</div>
        <div className="pagination admin-pagination"><span>Showing <strong>{Math.min((pageNumber - 1) * 20 + 1, page.total_items)}–{Math.min(pageNumber * 20, page.total_items)}</strong> of <strong>{page.total_items}</strong> accounts</span><div><button className="button secondary page-button" disabled={pageNumber <= 1 || loading} onClick={() => { setLoading(true); setPageNumber((value) => value - 1); }}>← Previous</button><button className="button secondary page-button" disabled={pageNumber >= page.total_pages || loading} onClick={() => { setLoading(true); setPageNumber((value) => value + 1); }}>Next →</button></div></div>
      </>}
    </section>

    {createOpen && <div className="inv-modal-backdrop" onKeyDown={handleModalKeyDown} onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) setCreateOpen(false); }}><section className="inv-modal" role="dialog" aria-modal="true" aria-labelledby="create-user-title">
      <div className="editor-heading"><div><p className="eyebrow">STAFF ACCOUNT</p><h2 id="create-user-title">Create account</h2></div><button className="icon-button close-button" aria-label="Close account form" disabled={busy} onClick={() => setCreateOpen(false)}>×</button></div>
      <p className="editor-description">The account, initial role, optional warehouse grants, and audit event are saved together.</p>
      <form className="inv-form" onSubmit={(event) => void submitCreate(event)}>
        <label htmlFor="managed-email">Email address <span>*</span></label><input id="managed-email" type="email" autoFocus required maxLength={320} value={createEmail} onChange={(event) => setCreateEmail(event.target.value)} />
        <label htmlFor="managed-password">Initial password <span>*</span></label><input id="managed-password" type="password" required minLength={12} maxLength={128} autoComplete="new-password" value={createPassword} onChange={(event) => setCreatePassword(event.target.value)} aria-describedby="managed-password-hint" /><small id="managed-password-hint" className="inv-form-hint">Use 12–128 characters. Share the initial password securely and ask the user to change it later.</small>
        <label htmlFor="managed-role">Initial role <span>*</span></label><select id="managed-role" value={createRole} onChange={(event) => { setCreateRole(event.target.value as RoleKey); setCreateScopes([]); }}>{displayedRoles.map((role) => <option key={role.key} value={role.key}>{role.name}</option>)}</select>
        {createRole === "manager" && <WarehouseChecklist warehouses={warehouses} selected={createScopes} onToggle={toggleCreateScope} />}
        {error && <p className="notice error" role="alert">{error}</p>}
        <div className="editor-actions"><button type="button" className="button secondary" disabled={busy} onClick={() => setCreateOpen(false)}>Cancel</button><button type="submit" className="button primary" disabled={busy}>{busy ? "Creating…" : "Create account"}</button></div>
      </form>
    </section></div>}

    {editUser && <div className="inv-modal-backdrop" onKeyDown={handleModalKeyDown} onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) setEditUser(null); }}><section className="inv-modal" role="dialog" aria-modal="true" aria-labelledby="edit-user-title">
      <div className="editor-heading"><div><p className="eyebrow">ACCESS ASSIGNMENT</p><h2 id="edit-user-title">Manage account</h2></div><button className="icon-button close-button" aria-label="Close access editor" disabled={busy} onClick={() => setEditUser(null)}>×</button></div>
      <p className="editor-description">{editUser.email}<br />Changes are recorded in the audit trail. Keep at least one active administrator.</p>
      <form className="inv-form" onSubmit={(event) => void submitEdit(event)}>
        <fieldset className="admin-fieldset"><legend>System roles</legend>{displayedRoles.map((role) => <label className="admin-check-row" key={role.key}><input type="checkbox" checked={editRoles.includes(role.key as RoleKey)} onChange={() => toggleRole(role.key as RoleKey)} /><span><strong>{role.name}</strong><small>{role.permissions.length} permissions</small></span></label>)}</fieldset>
        {editRoles.includes("manager") && <WarehouseChecklist warehouses={warehouses} selected={editScopes} onToggle={toggleEditScope} />}
        {error && <p className="notice error" role="alert">{error}</p>}
        <div className="editor-actions"><button type="button" className="button secondary" disabled={busy} onClick={() => setEditUser(null)}>Cancel</button><button type="submit" className="button primary" disabled={busy || !editRoles.length}>{busy ? "Saving…" : "Save access"}</button></div>
      </form>
    </section></div>}
  </div>;
}

function WarehouseChecklist({ warehouses, selected, onToggle }: { warehouses: Warehouse[]; selected: number[]; onToggle: (id: number) => void }) {
  return <fieldset className="admin-fieldset"><legend>Warehouse access <span className="inv-form-hint">(managers only)</span></legend>{warehouses.length ? warehouses.map((item) => <label className="admin-check-row" key={item.id}><input type="checkbox" checked={selected.includes(item.id)} onChange={() => onToggle(item.id)} /><span><strong>{item.name}</strong><small>{item.code}</small></span></label>) : <p className="inv-form-hint">No active warehouses are available to assign.</p>}</fieldset>;
}
function isRoleKey(value: string): value is RoleKey { return value === "normal_user" || value === "manager" || value === "admin"; }
function sameSet(a: Array<string | number>, b: Array<string | number>): boolean { return a.length === b.length && [...a].map(String).sort().every((value, index) => value === [...b].map(String).sort()[index]); }
function errorText(error: unknown, fallback: string): string { return error instanceof Error ? error.message : fallback; }
