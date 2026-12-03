"use client";

import { FormEvent, KeyboardEvent, useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  adjustInventory, AuditEvent, createSupplier, getAuditEvents, getInventoryBalances,
  getInventoryMovements, getProducts, getSuppliers, getWarehouses, InventoryBalance,
  InventoryMovement, Product, receiveInventory, Supplier, Warehouse,
} from "@/lib/api";

type InventoryView = "balances" | "movements" | "audit";
type RetryKey = { signature: string; key: string } | null;
const quantityPattern = "-?(0|[1-9][0-9]{0,10})(\\.[0-9]{1,3})?";

export function InventoryWorkspace({ isAdmin }: { isAdmin: boolean }) {
  const [warehouses, setWarehouses] = useState<Warehouse[]>([]);
  const [suppliers, setSuppliers] = useState<Supplier[]>([]);
  const [products, setProducts] = useState<Product[]>([]);
  const [balances, setBalances] = useState<InventoryBalance[]>([]);
  const [movements, setMovements] = useState<InventoryMovement[]>([]);
  const [audit, setAudit] = useState<AuditEvent[]>([]);
  const [auditFilters, setAuditFilters] = useState({ action: "", entityType: "", actorUserId: "" });
  const [auditFilterDraft, setAuditFilterDraft] = useState({ action: "", entityType: "", actorUserId: "" });
  const [warehouseId, setWarehouseId] = useState<number | null>(null);
  const [view, setView] = useState<InventoryView>("balances");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [receiveOpen, setReceiveOpen] = useState(false);
  const [adjustOpen, setAdjustOpen] = useState(false);
  const [supplierOpen, setSupplierOpen] = useState(false);
  const [supplierCode, setSupplierCode] = useState("");
  const [supplierName, setSupplierName] = useState("");
  const [supplierEmail, setSupplierEmail] = useState("");
  const [receiptProductId, setReceiptProductId] = useState("");
  const [receiptSupplierId, setReceiptSupplierId] = useState("");
  const [receiptQuantity, setReceiptQuantity] = useState("");
  const [receiptLotCode, setReceiptLotCode] = useState("");
  const [receiptExpiry, setReceiptExpiry] = useState("");
  const [receiptReference, setReceiptReference] = useState("");
  const [productQuery, setProductQuery] = useState("");
  const [adjustLotId, setAdjustLotId] = useState("");
  const [adjustDelta, setAdjustDelta] = useState("");
  const [adjustReason, setAdjustReason] = useState("");
  const [auditHasMore, setAuditHasMore] = useState(true);
  const receiptRetryRef = useRef<RetryKey>(null);
  const adjustRetryRef = useRef<RetryKey>(null);
  const inventoryRequestVersion = useRef(0);
  const auditRequestVersion = useRef(0);
  const modalReturnFocus = useRef<HTMLElement | null>(null);
  const supplierReturnFocus = useRef<HTMLElement | null>(null);

  const loadInventory = useCallback(async (selectedWarehouse: number, selectedView: "balances" | "movements") => {
    const version = ++inventoryRequestVersion.current;
    if (selectedView === "balances") {
      const items = await getInventoryBalances(selectedWarehouse);
      if (version === inventoryRequestVersion.current) setBalances(items);
    }
    if (selectedView === "movements") {
      const items = await getInventoryMovements(selectedWarehouse);
      if (version === inventoryRequestVersion.current) setMovements(items);
    }
  }, []);

  useEffect(() => {
    let current = true;
    Promise.all([getWarehouses(), getSuppliers(), getProducts({ perPage: 100 })])
      .then(([nextWarehouses, nextSuppliers, productPage]) => {
        if (!current) return;
        setWarehouses(nextWarehouses); setSuppliers(nextSuppliers); setProducts(productPage.items);
        setWarehouseId((selected) => selected && nextWarehouses.some((item) => item.id === selected) ? selected : nextWarehouses[0]?.id ?? null);
        setReceiptSupplierId(String(nextSuppliers[0]?.id ?? "")); setError("");
        if (!nextWarehouses.length) setLoading(false);
      })
      .catch((caught: unknown) => { if (current) { setError(message(caught, "Could not load your warehouses and suppliers.")); setLoading(false); } });
    return () => { current = false; };
  }, []);

  useEffect(() => {
    if (!warehouseId || view === "audit") return;
    let current = true;
    let requestVersion = -1;
    Promise.resolve().then(() => {
      const pending = loadInventory(warehouseId, view);
      requestVersion = inventoryRequestVersion.current;
      return pending;
    }).catch((caught: unknown) => { if (current) setError(message(caught, "Could not load inventory data.")); })
      .finally(() => { if (current && requestVersion === inventoryRequestVersion.current) setLoading(false); });
    return () => { current = false; inventoryRequestVersion.current += 1; };
  }, [warehouseId, view, loadInventory]);

  useEffect(() => {
    if (!receiveOpen) return;
    let current = true;
    const timer = window.setTimeout(() => {
      getProducts({ q: productQuery.trim() || undefined, perPage: 100 })
        .then((page) => { if (current) setProducts(page.items); })
        .catch((caught: unknown) => { if (current) setError(message(caught, "Could not search products.")); });
    }, 250);
    return () => { current = false; window.clearTimeout(timer); };
  }, [receiveOpen, productQuery]);

  useEffect(() => {
    if (view !== "audit") return;
    let current = true;
    const version = ++auditRequestVersion.current;
    getAuditEvents({ limit: 50, action: auditFilters.action || undefined, entityType: auditFilters.entityType || undefined, actorUserId: auditFilters.actorUserId ? Number(auditFilters.actorUserId) : undefined }).then((items) => { if (current && version === auditRequestVersion.current) { setAudit(items); setAuditHasMore(items.length === 50); } })
      .catch((caught: unknown) => { if (current) setError(message(caught, "Could not load audit history.")); })
      .finally(() => { if (current && version === auditRequestVersion.current) setLoading(false); });
    return () => { current = false; auditRequestVersion.current += 1; };
  }, [view, auditFilters]);

  const selectedWarehouse = useMemo(() => warehouses.find((item) => item.id === warehouseId) ?? null, [warehouses, warehouseId]);
  async function refresh() {
    setLoading(true); setError("");
    try {
      if (view === "audit") {
        const items = await getAuditEvents({ limit: 50, action: auditFilters.action || undefined, entityType: auditFilters.entityType || undefined, actorUserId: auditFilters.actorUserId ? Number(auditFilters.actorUserId) : undefined }); setAudit(items); setAuditHasMore(items.length === 50); return;
      }
      if (warehouseId) await loadInventory(warehouseId, view);
    } catch (caught) { setError(message(caught, "Refresh failed. Try again.")); }
    finally { setLoading(false); }
  }

  async function submitReceipt(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!warehouseId) return;
    const payload = {
      warehouse_id: warehouseId, product_id: Number(receiptProductId), supplier_id: Number(receiptSupplierId),
      quantity: receiptQuantity, supplier_lot_code: receiptLotCode.trim(),
      ...(receiptExpiry ? { expiry_date: receiptExpiry } : {}),
      ...(receiptReference.trim() ? { external_reference: receiptReference.trim() } : {}),
    };
    if (!Number.isFinite(Number(payload.quantity)) || Number(payload.quantity) <= 0) { setError("Enter a quantity greater than zero."); return; }
    setBusy(true); setError("");
    const key = getRetryKey(receiptRetryRef, payload);
    try {
      const result = await receiveInventory(payload, key);
      receiptRetryRef.current = null; setReceiveOpen(false); setReceiptQuantity(""); setReceiptLotCode(""); setReceiptExpiry(""); setReceiptReference("");
      setNotice(result.idempotent_replay ? "The earlier receipt was confirmed. Stock was not added twice." : "Stock received and provenance recorded.");
      if (view !== "balances") setView("balances");
      else {
        setLoading(true);
        try { await loadInventory(warehouseId, "balances"); }
        catch { setError("Receipt was saved, but the balance refresh failed. Use Refresh to reload it."); }
        finally { setLoading(false); }
      }
    } catch (caught) { setError(message(caught, "The receipt could not be confirmed. Retry with the same details to avoid a duplicate.")); }
    finally { setBusy(false); }
  }

  async function submitAdjustment(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!warehouseId) return;
    const payload = { warehouse_id: warehouseId, lot_id: Number(adjustLotId), delta: adjustDelta.trim(), reason: adjustReason.trim() };
    if (!payload.delta || Number(payload.delta) === 0) { setError("Enter a non-zero quantity delta."); return; }
    if (payload.delta.startsWith("-") && !window.confirm("This will remove stock from the selected lot. Continue?")) return;
    setBusy(true); setError("");
    const key = getRetryKey(adjustRetryRef, payload);
    try {
      const result = await adjustInventory(payload, key);
      adjustRetryRef.current = null; setAdjustOpen(false); setAdjustDelta(""); setAdjustReason("");
      setNotice(result.idempotent_replay ? "The earlier adjustment was confirmed. Stock was not changed twice." : "Adjustment recorded with its reason.");
      if (view !== "balances") setView("balances");
      else {
        setLoading(true);
        try { await loadInventory(warehouseId, "balances"); }
        catch { setError("Adjustment was saved, but the balance refresh failed. Use Refresh to reload it."); }
        finally { setLoading(false); }
      }
    } catch (caught) { setError(message(caught, "The adjustment could not be confirmed. Retry with the same details.")); }
    finally { setBusy(false); }
  }

  async function submitSupplier(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError("");
    try {
      const created = await createSupplier({ code: supplierCode.trim(), name: supplierName.trim(), ...(supplierEmail.trim() ? { contact_email: supplierEmail.trim() } : {}) });
      setSuppliers((current) => [...current, created].sort((a, b) => a.name.localeCompare(b.name)));
      setReceiptSupplierId(String(created.id)); setSupplierOpen(false); setSupplierCode(""); setSupplierName(""); setSupplierEmail(""); setNotice("Supplier created.");
    } catch (caught) { setError(message(caught, "Could not create the supplier.")); }
    finally { setBusy(false); }
  }

  async function loadOlderAudit() {
    const oldest = audit.at(-1)?.id;
    if (!oldest || busy) return;
    setBusy(true);
    try { const page = await getAuditEvents({ beforeId: oldest, limit: 50, action: auditFilters.action || undefined, entityType: auditFilters.entityType || undefined, actorUserId: auditFilters.actorUserId ? Number(auditFilters.actorUserId) : undefined }); setAudit((current) => [...current, ...page]); setAuditHasMore(page.length === 50); }
    catch (caught) { setError(message(caught, "Could not load older audit events.")); }
    finally { setBusy(false); }
  }

  function setInventoryView(next: InventoryView) { if (next !== view) setLoading(true); setView(next); setError(""); setNotice(""); }
  function applyAuditFilters(event: FormEvent<HTMLFormElement>) { event.preventDefault(); setAudit([]); setLoading(true); setError(""); setAuditFilters({ action: auditFilterDraft.action.trim(), entityType: auditFilterDraft.entityType.trim(), actorUserId: auditFilterDraft.actorUserId.trim() }); }

  function openModal(open: (value: boolean) => void) {
    modalReturnFocus.current = document.activeElement as HTMLElement | null;
    setError(""); open(true);
  }
  function openSupplierModal() {
    if (receiveOpen || adjustOpen) supplierReturnFocus.current = document.activeElement as HTMLElement | null;
    else modalReturnFocus.current = document.activeElement as HTMLElement | null;
    setError(""); setSupplierOpen(true);
  }
  function handleModalKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key === "Escape") { setReceiveOpen(false); setAdjustOpen(false); setSupplierOpen(false); return; }
    if (event.key !== "Tab") return;
    const dialog = (event.target as HTMLElement).closest<HTMLElement>('[role="dialog"]');
    if (!dialog) return;
    const controls = Array.from(dialog.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])'));
    if (!controls.length) return;
    if (event.shiftKey && document.activeElement === controls[0]) { event.preventDefault(); controls.at(-1)?.focus(); }
    else if (!event.shiftKey && document.activeElement === controls.at(-1)) { event.preventDefault(); controls[0].focus(); }
  }

  useEffect(() => {
    if (receiveOpen || adjustOpen || supplierOpen) return;
    modalReturnFocus.current?.focus(); modalReturnFocus.current = null;
  }, [receiveOpen, adjustOpen, supplierOpen]);
  useEffect(() => {
    if (supplierOpen || (!receiveOpen && !adjustOpen)) return;
    supplierReturnFocus.current?.focus(); supplierReturnFocus.current = null;
  }, [supplierOpen, receiveOpen, adjustOpen]);

  return (
    <div className="inventory-workspace">
      <div className="page-heading inv-page-heading">
        <div><p className="eyebrow">STOCK CONTROL</p><h1>Inventory</h1><p className="page-description">Track quantities by warehouse and follow each lot back to its source.</p></div>
        <div className="inv-actions"><button className="button secondary" type="button" onClick={() => void refresh()} disabled={loading || busy}>↻ Refresh</button><button className="button secondary" type="button" onClick={() => { openModal(setAdjustOpen); setInventoryView("balances"); }} disabled={busy || !warehouseId || balances.length === 0}>− Adjust</button><button className="button primary" type="button" onClick={() => { openModal(setReceiveOpen); setInventoryView("balances"); }} disabled={busy || !warehouseId || suppliers.length === 0 || products.length === 0}>＋ Receive stock</button></div>
      </div>

      {notice && <div className="notice success inv-notice" role="status"><span>✓</span>{notice}<button aria-label="Dismiss message" onClick={() => setNotice("")}>×</button></div>}
      {error && !receiveOpen && !adjustOpen && !supplierOpen && <div className="notice error inv-notice" role="alert"><span>!</span>{error}<button aria-label="Dismiss message" onClick={() => setError("")}>×</button></div>}

      <section className="panel inv-overview">
        <div className="inv-overview-copy"><span className="inv-warehouse-icon">⌂</span><div><span className="summary-label">CURRENT WAREHOUSE</span><strong>{selectedWarehouse?.name ?? (loading ? "Loading…" : "No warehouse access")}</strong><small>{selectedWarehouse ? `${selectedWarehouse.code} · Scoped inventory view` : "Ask an administrator to grant warehouse access."}</small></div></div>
        <label className="inv-warehouse-select"><span>Warehouse</span><select value={warehouseId ?? ""} onChange={(event) => { const next = event.target.value ? Number(event.target.value) : null; if (next !== warehouseId && view !== "audit") setLoading(true); setWarehouseId(next); setBalances([]); setMovements([]); }} disabled={warehouses.length === 0}><option value="" disabled>Select warehouse</option>{warehouses.map((item) => <option key={item.id} value={item.id}>{item.code} — {item.name}</option>)}</select></label>
      </section>

      {isAdmin && suppliers.length === 0 && !loading && <div className="inv-empty-prerequisite"><span>Supplier setup is needed before receiving stock.</span><button className="text-button" onClick={openSupplierModal}>Add the first supplier</button></div>}
      {!isAdmin && suppliers.length === 0 && !loading && <div className="inv-empty-prerequisite">No active suppliers are available. Ask an administrator to add a supplier.</div>}

      <div className="inv-tabs" role="tablist" aria-label="Inventory views">
        <button role="tab" aria-selected={view === "balances"} className={view === "balances" ? "active" : ""} onClick={() => setInventoryView("balances")}>On hand <span>{balances.length}</span></button>
        <button role="tab" aria-selected={view === "movements"} className={view === "movements" ? "active" : ""} onClick={() => setInventoryView("movements")}>Movement history</button>
        {isAdmin && <button role="tab" aria-selected={view === "audit"} className={view === "audit" ? "active" : ""} onClick={() => setInventoryView("audit")}>Audit trail</button>}
      </div>

      <section className="panel inv-panel">
        <div className="panel-heading inv-panel-heading"><div><h2>{view === "balances" ? "Lot balances" : view === "movements" ? "Movement history" : "Audit trail"}</h2><p>{view === "balances" ? "Each row is a product lot with supplier provenance." : view === "movements" ? "Immutable receipt and adjustment events for this warehouse." : "Recent security and business events, newest first."}</p></div><span className="inv-count">{view === "balances" ? balances.length : view === "movements" ? movements.length : audit.length} records</span></div>
        {view === "audit" && <form className="audit-filter-form" onSubmit={applyAuditFilters}><label>Action<input value={auditFilterDraft.action} onChange={(event) => setAuditFilterDraft({ ...auditFilterDraft, action: event.target.value })} placeholder="e.g. user.status_changed" /></label><label>Entity type<input value={auditFilterDraft.entityType} onChange={(event) => setAuditFilterDraft({ ...auditFilterDraft, entityType: event.target.value })} placeholder="user, product, inventory_transaction" /></label><label>Actor ID<input inputMode="numeric" pattern="[0-9]*" value={auditFilterDraft.actorUserId} onChange={(event) => setAuditFilterDraft({ ...auditFilterDraft, actorUserId: event.target.value.replace(/\D/g, "") })} placeholder="Any actor" /></label><button className="button primary" type="submit" disabled={loading}>Apply filters</button></form>}
        {loading ? <div className="loading-state" role="status"><span className="spinner" />Loading inventory…</div> : !selectedWarehouse && view !== "audit" ? <InventoryEmpty title="No warehouse access" detail="Ask an administrator to assign your account to a warehouse." /> : view === "balances" ? <BalanceList items={balances} onAdjust={(balance) => { setAdjustLotId(String(balance.lot_id)); openModal(setAdjustOpen); setError(""); }} canAdjust={true} /> : view === "movements" ? <MovementList items={movements} /> : <AuditList items={audit} hasMore={auditHasMore} busy={busy} onLoadMore={() => void loadOlderAudit()} />}
      </section>

      {isAdmin && <button className="inv-supplier-link" onClick={openSupplierModal}>Manage suppliers <span>↗</span></button>}

      {receiveOpen && <div className="inv-modal-backdrop" onKeyDown={handleModalKeyDown} onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) setReceiveOpen(false); }}>
        <section className="inv-modal" role="dialog" aria-modal="true" aria-labelledby="receive-title">
          <div className="editor-heading"><div><p className="eyebrow">NEW STOCK OPERATION</p><h2 id="receive-title">Receive stock</h2></div><button className="icon-button close-button" aria-label="Close receipt form" onClick={() => setReceiveOpen(false)}>×</button></div>
          <p className="editor-description">A receipt creates a traceable supplier lot and increases on-hand stock at {selectedWarehouse?.name ?? "the selected warehouse"}.</p>
          <form className="inv-form" onSubmit={(event) => void submitReceipt(event)}>
            <label htmlFor="receive-product-search">Find product</label><input id="receive-product-search" autoFocus value={productQuery} onChange={(event) => setProductQuery(event.target.value)} placeholder="Search by name or SKU prefix" />
            <label htmlFor="receive-product">Product <span>*</span></label><select id="receive-product" required value={receiptProductId} onChange={(event) => setReceiptProductId(event.target.value)}><option value="" disabled>Select a product</option>{products.map((item) => <option key={item.id} value={item.id}>{item.sku} — {item.name}</option>)}</select>
            <label htmlFor="receive-supplier">Supplier <span>*</span></label><div className="inv-select-row"><select id="receive-supplier" required value={receiptSupplierId} onChange={(event) => setReceiptSupplierId(event.target.value)}><option value="" disabled>Select a supplier</option>{suppliers.map((item) => <option key={item.id} value={item.id}>{item.name} · {item.code}</option>)}</select>{isAdmin && <button type="button" className="button secondary" onClick={openSupplierModal}>＋ New</button>}</div>
            <label htmlFor="receive-quantity">Quantity <span>*</span></label><input id="receive-quantity" required inputMode="decimal" pattern="(0|[1-9][0-9]{0,10})(\.[0-9]{1,3})?" value={receiptQuantity} onChange={(event) => setReceiptQuantity(event.target.value)} placeholder="e.g. 24 or 1.500" />
            <div className="form-grid"><div><label htmlFor="receive-lot">Supplier lot code</label><input id="receive-lot" maxLength={128} value={receiptLotCode} onChange={(event) => setReceiptLotCode(event.target.value)} placeholder="Optional" /></div><div><label htmlFor="receive-expiry">Expiry date</label><input id="receive-expiry" type="date" value={receiptExpiry} onChange={(event) => setReceiptExpiry(event.target.value)} /></div></div>
            <label htmlFor="receive-reference">Receipt reference</label><input id="receive-reference" maxLength={128} value={receiptReference} onChange={(event) => setReceiptReference(event.target.value)} placeholder="Invoice or delivery note (optional)" />
            <p className="inv-form-hint">The server records this as one movement. Decimal quantities support up to three fractional digits.</p>
            {error && <p className="notice error" role="alert">{error}</p>}
            <div className="editor-actions"><button type="button" className="button secondary" disabled={busy} onClick={() => setReceiveOpen(false)}>Cancel</button><button type="submit" className="button primary" disabled={busy || !warehouseId || !receiptSupplierId || !receiptProductId}>{busy ? "Recording…" : "Confirm receipt"}</button></div>
          </form>
        </section>
      </div>}

      {adjustOpen && <div className="inv-modal-backdrop" onKeyDown={handleModalKeyDown} onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) setAdjustOpen(false); }}>
        <section className="inv-modal" role="dialog" aria-modal="true" aria-labelledby="adjust-title">
          <div className="editor-heading"><div><p className="eyebrow">CORRECT ON-HAND STOCK</p><h2 id="adjust-title">Adjust inventory</h2></div><button className="icon-button close-button" aria-label="Close adjustment form" onClick={() => setAdjustOpen(false)}>×</button></div>
          <p className="editor-description">Choose a lot, enter a positive or negative delta, and record why the count changed.</p>
          <form className="inv-form" onSubmit={(event) => void submitAdjustment(event)}>
            <label htmlFor="adjust-lot">Product lot <span>*</span></label><select id="adjust-lot" autoFocus required value={adjustLotId} onChange={(event) => setAdjustLotId(event.target.value)}><option value="" disabled>Select a lot</option>{balances.map((item) => <option key={item.lot_id} value={item.lot_id}>{item.sku} · {item.product_name} · Lot {item.supplier_lot_code || `#${item.lot_id}`} · {item.quantity_on_hand} {item.unit_code}</option>)}</select>
            <label htmlFor="adjust-delta">Quantity change <span>*</span></label><input id="adjust-delta" required inputMode="decimal" pattern={quantityPattern} value={adjustDelta} onChange={(event) => setAdjustDelta(event.target.value)} placeholder="e.g. -2.000 or 3" aria-describedby="adjust-delta-help" /><small id="adjust-delta-help" className="inv-form-hint">Use a minus sign to remove stock. Stock cannot go below zero.</small>
            <label htmlFor="adjust-reason">Reason <span>*</span></label><textarea id="adjust-reason" required minLength={1} maxLength={500} rows={3} value={adjustReason} onChange={(event) => setAdjustReason(event.target.value)} placeholder="Explain the physical count or correction" />
            {error && <p className="notice error" role="alert">{error}</p>}
            <div className="editor-actions"><button type="button" className="button secondary" disabled={busy} onClick={() => setAdjustOpen(false)}>Cancel</button><button type="submit" className="button primary" disabled={busy || !adjustLotId}>{busy ? "Recording…" : "Record adjustment"}</button></div>
          </form>
        </section>
      </div>}

      {supplierOpen && isAdmin && <div className="inv-modal-backdrop" onKeyDown={handleModalKeyDown} onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) setSupplierOpen(false); }}>
        <section className="inv-modal compact-editor" role="dialog" aria-modal="true" aria-labelledby="supplier-title">
          <div className="editor-heading"><div><p className="eyebrow">SUPPLIER DIRECTORY</p><h2 id="supplier-title">Add supplier</h2></div><button className="icon-button close-button" aria-label="Close supplier form" onClick={() => setSupplierOpen(false)}>×</button></div>
          <form className="inv-form" onSubmit={(event) => void submitSupplier(event)}>
            <label htmlFor="supplier-name">Supplier name <span>*</span></label><input id="supplier-name" autoFocus required maxLength={200} value={supplierName} onChange={(event) => setSupplierName(event.target.value)} placeholder="e.g. North Star Trading" />
            <label htmlFor="supplier-code">Supplier code <span>*</span></label><input id="supplier-code" required maxLength={64} value={supplierCode} onChange={(event) => setSupplierCode(event.target.value)} placeholder="e.g. NST-01" />
            <label htmlFor="supplier-email">Contact email</label><input id="supplier-email" type="email" maxLength={320} value={supplierEmail} onChange={(event) => setSupplierEmail(event.target.value)} placeholder="Optional" />
            {error && <p className="notice error" role="alert">{error}</p>}
            <div className="editor-actions"><button type="button" className="button secondary" disabled={busy} onClick={() => setSupplierOpen(false)}>Cancel</button><button type="submit" className="button primary" disabled={busy}>{busy ? "Saving…" : "Create supplier"}</button></div>
          </form>
        </section>
      </div>}
    </div>
  );
}

function BalanceList({ items, onAdjust, canAdjust }: { items: InventoryBalance[]; onAdjust: (item: InventoryBalance) => void; canAdjust: boolean }) {
  if (!items.length) return <InventoryEmpty title="No stock on hand" detail="Receive stock to create a supplier-traceable lot at this warehouse." />;
  return <div className="inv-record-list">{items.map((item) => <article className="inv-record" key={item.lot_id}>
    <span className="inv-record-icon">{item.product_name.slice(0, 1).toUpperCase()}</span>
    <div className="inv-record-main"><strong>{item.product_name}</strong><small>{item.sku} · Lot {item.supplier_lot_code || `#${item.lot_id}`}</small><span>From {item.supplier_name}{item.expiry_date ? ` · Expires ${item.expiry_date}` : " · No expiry date"}</span></div>
    <div className="inv-record-quantity"><strong>{item.quantity_on_hand}</strong><small>{item.unit_code}</small></div>
    {canAdjust && <button className="button secondary inv-row-action" onClick={() => onAdjust(item)}>Adjust</button>}
  </article>)}</div>;
}

function MovementList({ items }: { items: InventoryMovement[] }) {
  if (!items.length) return <InventoryEmpty title="No movements yet" detail="Receipts and adjustments will appear here with their lot and actor details." />;
  return <div className="inv-record-list">{items.map((item) => <article className="inv-record inv-movement" key={item.id}>
    <span className={`inv-movement-icon ${item.quantity_delta.startsWith("-") ? "negative" : "positive"}`}>{item.quantity_delta.startsWith("-") ? "−" : "+"}</span>
    <div className="inv-record-main"><strong>{item.product_name} <span className="inv-type">{item.type}</span></strong><small>{item.sku} · Lot {item.supplier_lot_code || `#${item.lot_id}`} · {item.supplier_name}</small><span>{item.reason || item.external_reference || "Supplier receipt"} · User #{item.actor_user_id}</span></div>
    <div className="inv-movement-right"><strong className={item.quantity_delta.startsWith("-") ? "negative-text" : "positive-text"}>{item.quantity_delta}</strong><time dateTime={item.occurred_at}>{formatDate(item.occurred_at)}</time></div>
  </article>)}</div>;
}

function AuditList({ items, hasMore, busy, onLoadMore }: { items: AuditEvent[]; hasMore: boolean; busy: boolean; onLoadMore: () => void }) {
  if (!items.length) return <InventoryEmpty title="No audit events yet" detail="Business and security events will appear here after an action is recorded." />;
  return <><div className="inv-record-list">{items.map((item) => <article className="inv-record inv-audit" key={item.id}>
    <span className="inv-audit-icon">↗</span><div className="inv-record-main"><strong>{humanize(item.action)}</strong><small>{item.entity_type}{item.entity_id ? ` #${item.entity_id}` : ""} · {item.actor_user_id ? `User #${item.actor_user_id}` : "System"}</small><span>Request {item.request_id || "not available"} · {JSON.stringify(item.details)}</span></div><time dateTime={item.occurred_at}>{formatDate(item.occurred_at)}</time>
  </article>)}</div>{hasMore && <div className="inv-load-older"><button className="button secondary" disabled={busy} onClick={onLoadMore}>{busy ? "Loading…" : "Load older events"}</button></div>}</>;
}

function InventoryEmpty({ title, detail }: { title: string; detail: string }) { return <div className="empty-state inv-empty"><span className="empty-icon">▤</span><h3>{title}</h3><p>{detail}</p></div>; }
function getRetryKey(ref: { current: RetryKey }, payload: object): string {
  const signature = JSON.stringify(payload);
  if (ref.current?.signature !== signature) ref.current = { signature, key: createOperationKey() };
  return ref.current.key;
}
function createOperationKey(): string {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const bytes = new Uint8Array(24); crypto.getRandomValues(bytes);
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
}
function message(error: unknown, fallback: string): string { return error instanceof Error ? error.message : fallback; }
function formatDate(value: string): string { return new Intl.DateTimeFormat("en-BD", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function humanize(value: string): string { return value.split(".").map((part) => part.replaceAll("_", " ")).join(" · "); }
