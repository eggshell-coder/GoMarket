"use client";

import { FormEvent, KeyboardEvent, useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ApiError,
  archiveCategory,
  archiveProduct,
  Category,
  CategoryInput,
  createCategory,
  createProduct,
  getCategories,
  getProducts,
  Product,
  ProductInput,
  ProductPage,
  updateCategory,
  updateProduct,
  UserProfile,
} from "@/lib/api";
import { InventoryWorkspace } from "@/components/inventory-workspace";
import { AdminWorkspace } from "@/components/admin-workspace";

interface CatalogWorkspaceProps {
  profile: UserProfile;
  onLogout: () => Promise<void>;
}

const emptyProduct = (): ProductInput => ({
  category_id: 0,
  sku: "",
  name: "",
  description: "",
  unit_code: "each",
  unit_price: "",
});

const emptyCategory = (): CategoryInput => ({ name: "", description: "", parent_category_id: null });

export function CatalogWorkspace({ profile, onLogout }: CatalogWorkspaceProps) {
  const [categories, setCategories] = useState<Category[]>([]);
  const [productPage, setProductPage] = useState<ProductPage | null>(null);
  const [loadedFilters, setLoadedFilters] = useState<{ search: string; category: number | "all"; page: number }>({ search: "", category: "all", page: 1 });
  const [search, setSearch] = useState("");
  const [categoryFilter, setCategoryFilter] = useState<number | "all">("all");
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [productEditorOpen, setProductEditorOpen] = useState(false);
  const [editingProduct, setEditingProduct] = useState<Product | null>(null);
  const [productForm, setProductForm] = useState<ProductInput>(emptyProduct());
  const [categoryEditorOpen, setCategoryEditorOpen] = useState(false);
  const [editingCategory, setEditingCategory] = useState<Category | null>(null);
  const [categoryForm, setCategoryForm] = useState<CategoryInput>(emptyCategory());
  const [activeSection, setActiveSection] = useState<"products" | "categories" | "inventory" | "admin">("products");
  const returnFocusRef = useRef<HTMLElement | null>(null);

  const isAdmin = profile.roles.includes("admin");
  const canManageProducts = isAdmin || profile.roles.includes("manager");
  const canManageCategories = isAdmin;
  const canUseInventory = isAdmin || profile.roles.includes("manager");
  const categoryById = useMemo(() => new Map(categories.map((category) => [category.id, category])), [categories]);

  const loadCategories = useCallback(async () => {
    return getCategories();
  }, []);

  const loadProducts = useCallback(async (query: string, filter: number | "all", requestedPage: number) => {
    return getProducts({
      q: query.trim(),
      categoryId: filter === "all" ? undefined : filter,
      page: requestedPage,
      perPage: 20,
    });
  }, []);

  useEffect(() => {
    let current = true;
    Promise.all([loadCategories(), loadProducts(search, categoryFilter, page)])
      .then(([nextCategories, products]) => {
        if (!current) return;
        setCategories(nextCategories);
        setProductPage(products);
        setLoadedFilters({ search: search.trim(), category: categoryFilter, page });
        setError("");
      })
      .catch((caught: unknown) => {
        if (!current) return;
        const apiError = caught as ApiError;
        setError(apiError.message || "Could not load the catalog.");
      })
      .finally(() => {
        if (current) setLoading(false);
      });
    return () => {
      current = false;
    };
  }, [loadCategories, loadProducts, search, categoryFilter, page]);

  useEffect(() => {
    if (!productEditorOpen && !categoryEditorOpen) returnFocusRef.current?.focus();
  }, [productEditorOpen, categoryEditorOpen]);

  async function reloadCatalog() {
    const [nextCategories, nextProducts] = await Promise.all([
      getCategories(),
      getProducts({ q: search.trim(), categoryId: categoryFilter === "all" ? undefined : categoryFilter, page, perPage: 20 }),
    ]);
    setCategories(nextCategories);
    setProductPage(nextProducts);
  }

  function startNewProduct() {
    if (categories.length === 0) {
      setError(canManageCategories ? "Create a category before adding products." : "Ask an administrator to create a category before adding products.");
      if (canManageCategories) setActiveSection("categories");
      return;
    }
    returnFocusRef.current = document.activeElement as HTMLElement | null;
    setEditingProduct(null);
    setProductForm({ ...emptyProduct(), category_id: categories[0]?.id ?? 0 });
    setProductEditorOpen(true);
    setError("");
    setNotice("");
  }

  function startEditProduct(product: Product) {
    returnFocusRef.current = document.activeElement as HTMLElement | null;
    setEditingProduct(product);
    setProductForm({
      category_id: product.category_id,
      sku: product.sku,
      name: product.name,
      description: product.description ?? "",
      unit_code: product.unit_code,
      unit_price: product.unit_price,
    });
    setProductEditorOpen(true);
    setError("");
    setNotice("");
  }

  async function submitProduct(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (editingProduct) await updateProduct(editingProduct.id, productForm);
      else await createProduct(productForm);
      setProductEditorOpen(false);
      setNotice(editingProduct ? "Product updated." : "Product created.");
      await reloadCatalog();
    } catch (caught) {
      setError(errorMessage(caught, "Could not save the product."));
    } finally {
      setBusy(false);
    }
  }

  async function handleArchiveProduct(product: Product) {
    if (!window.confirm(`Archive ${product.name} (${product.sku})? It will remain in historical records.`)) return;
    setBusy(true);
    setError("");
    try {
      await archiveProduct(product.id);
      setNotice(`${product.name} archived.`);
      await reloadCatalog();
    } catch (caught) {
      setError(errorMessage(caught, "Could not archive the product."));
    } finally {
      setBusy(false);
    }
  }

  function startNewCategory() {
    returnFocusRef.current = document.activeElement as HTMLElement | null;
    setEditingCategory(null);
    setCategoryForm(emptyCategory());
    setCategoryEditorOpen(true);
    setError("");
    setNotice("");
  }

  function startEditCategory(category: Category) {
    returnFocusRef.current = document.activeElement as HTMLElement | null;
    setEditingCategory(category);
    setCategoryForm({
      name: category.name,
      description: category.description ?? "",
      parent_category_id: category.parent_category_id,
    });
    setCategoryEditorOpen(true);
    setError("");
    setNotice("");
  }

  async function submitCategory(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (editingCategory) await updateCategory(editingCategory.id, categoryForm);
      else await createCategory(categoryForm);
      setCategoryEditorOpen(false);
      setNotice(editingCategory ? "Category updated." : "Category created.");
      await reloadCatalog();
    } catch (caught) {
      setError(errorMessage(caught, "Could not save the category."));
    } finally {
      setBusy(false);
    }
  }

  async function handleArchiveCategory(category: Category) {
    if (!window.confirm(`Archive category “${category.name}”? Active products and child categories must be reassigned first.`)) return;
    setBusy(true);
    setError("");
    try {
      await archiveCategory(category.id);
      setNotice(`${category.name} archived.`);
      if (categoryFilter === category.id) setCategoryFilter("all");
      await reloadCatalog();
    } catch (caught) {
      setError(errorMessage(caught, "Could not archive the category."));
    } finally {
      setBusy(false);
    }
  }

  const products = productPage?.items ?? [];
  const updatingResults = !loading && (
    loadedFilters.search !== search.trim() || loadedFilters.category !== categoryFilter || loadedFilters.page !== page
  );

  function handleEditorKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key === "Escape") {
      setProductEditorOpen(false);
      setCategoryEditorOpen(false);
      return;
    }
    if (event.key !== "Tab") return;
    const dialog = (event.target as HTMLElement).closest<HTMLElement>('[role="dialog"]');
    if (!dialog) return;
    const focusable = Array.from(dialog.querySelectorAll<HTMLElement>(
      'button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])',
    ));
    if (focusable.length === 0) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a href="#catalog" className="brand-lockup">
          <span className="brand-mark" aria-hidden="true">G</span>
          <span>GoMarket</span>
        </a>
        <div className="org-switcher">
          <span className="org-avatar">GM</span>
          <span><strong>GoMarket Demo</strong><small>Organization</small></span>
          <span className="chevron" aria-hidden="true">⌄</span>
        </div>
        <p className="nav-label">WORKSPACE</p>
        <nav className="main-nav" aria-label="Main navigation">
          <button className={`nav-item ${activeSection === "products" ? "selected" : ""}`} onClick={() => setActiveSection("products")}>
            <span className="nav-icon" aria-hidden="true">▦</span><span>Products</span><span className="nav-count">{productPage?.total_items ?? "—"}</span>
          </button>
          <button className={`nav-item ${activeSection === "categories" ? "selected" : ""}`} onClick={() => setActiveSection("categories")}>
            <span className="nav-icon" aria-hidden="true">◇</span><span>Categories</span>
          </button>
          {canUseInventory && <button className={`nav-item ${activeSection === "inventory" ? "selected" : ""}`} onClick={() => setActiveSection("inventory")}>
            <span className="nav-icon" aria-hidden="true">▤</span><span>Inventory</span>
          </button>}
          {isAdmin && <button className={`nav-item ${activeSection === "admin" ? "selected" : ""}`} onClick={() => setActiveSection("admin")}>
            <span className="nav-icon" aria-hidden="true">♙</span><span>Team & access</span>
          </button>}
          <button className="nav-item disabled" disabled title="Reporting is planned for a later phase">
            <span className="nav-icon" aria-hidden="true">⌁</span><span>Reports</span>
          </button>
        </nav>
        <div className="sidebar-bottom">
          <div className="help-card"><span className="help-icon">?</span><div><strong>Need a hand?</strong><small>Read the quick guide</small></div><span aria-hidden="true">↗</span></div>
          <div className="user-menu">
            <span className="user-avatar">{profile.email.slice(0, 1).toUpperCase()}</span>
            <span className="user-details"><strong>{profile.email}</strong><small>{profile.roles.map(roleLabel).join(" · ")}</small></span>
            <button className="icon-button logout-button" type="button" aria-label="Sign out" title="Sign out" onClick={() => void onLogout()}>↪</button>
          </div>
        </div>
      </aside>

      <main className="main-content" id="catalog">
        <header className="topbar">
          <div className="breadcrumbs"><span>Workspace</span><span aria-hidden="true">/</span><strong>{activeSection === "products" ? "Products" : activeSection === "categories" ? "Categories" : activeSection === "inventory" ? "Inventory" : "Team & access"}</strong></div>
          <div className="topbar-actions"><span className="connection-pill"><i /> Session active</span><span className="topbar-avatar">{profile.email.slice(0, 1).toUpperCase()}</span></div>
        </header>

        <section className="content-area">
          {activeSection !== "inventory" && activeSection !== "admin" && <div className="page-heading">
            <div>
              <p className="eyebrow">CATALOG MANAGEMENT</p>
              <h1>{activeSection === "products" ? "Products" : "Categories"}</h1>
              <p className="page-description">{activeSection === "products" ? "Keep your product information organized and easy to find." : "Organize products into clear, manageable groups."}</p>
            </div>
            {activeSection === "products" && canManageProducts && <button className="button primary add-button" onClick={startNewProduct} disabled={categories.length === 0} title={categories.length === 0 ? "Create a category before adding products" : undefined}><span>＋</span> Add product</button>}
            {activeSection === "categories" && canManageCategories && <button className="button primary add-button" onClick={startNewCategory}><span>＋</span> Add category</button>}
          </div>}

          {activeSection !== "inventory" && activeSection !== "admin" && notice && <div className="notice success" role="status"><span>✓</span>{notice}<button aria-label="Dismiss message" onClick={() => setNotice("")}>×</button></div>}
          {activeSection !== "inventory" && activeSection !== "admin" && error && <div className="notice error" role="alert"><span>!</span>{error}<button aria-label="Dismiss message" onClick={() => setError("")}>×</button></div>}

          {activeSection === "inventory" ? <InventoryWorkspace isAdmin={isAdmin} /> : activeSection === "admin" ? <AdminWorkspace currentUserId={profile.id} /> : activeSection === "products" ? (
            <>
              <div className="summary-grid">
                <article className="summary-card"><span className="summary-icon product-icon">▦</span><div><span className="summary-label">ACTIVE PRODUCTS</span><strong>{productPage?.total_items ?? "—"}</strong><small>In your catalog</small></div><span className="summary-trend">↗</span></article>
                <article className="summary-card"><span className="summary-icon category-icon">◇</span><div><span className="summary-label">CATEGORIES</span><strong>{categories.length}</strong><small>Active groups</small></div><span className="summary-trend">↗</span></article>
                <article className="summary-card quiet-card"><span className="summary-icon inventory-icon">▤</span><div><span className="summary-label">WAREHOUSE STOCK</span><strong>Lots</strong><small>Tracked by warehouse</small></div><span className="summary-trend muted">→</span></article>
              </div>

              <section className="panel catalog-panel" aria-labelledby="product-list-heading">
                <div className="panel-heading">
                  <div><h2 id="product-list-heading">Product catalog</h2><p>Search and manage your active products.</p></div>
                </div>
                <div className="toolbar">
                  <label className="search-field"><span aria-hidden="true">⌕</span><input aria-label="Search products by name or SKU prefix" placeholder="Search by name or SKU prefix…" value={search} onChange={(event) => { setSearch(event.target.value); setPage(1); }} /></label>
                  <label className="filter-field"><span className="filter-label">Category</span><select aria-label="Filter by category" value={categoryFilter} onChange={(event) => { setCategoryFilter(event.target.value === "all" ? "all" : Number(event.target.value)); setPage(1); }}><option value="all">All categories</option>{categories.map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}</select></label>
                  <button className="button secondary filter-button" type="button" onClick={() => { setSearch(""); setCategoryFilter("all"); setPage(1); }}>↻ <span>Reset</span></button>
                  {updatingResults && <span className="refreshing-label" role="status"><span className="spinner" /> Updating results…</span>}
                </div>
                {loading ? <LoadingState label="Loading products…" /> : products.length === 0 ? <EmptyState search={search} canManage={canManageProducts} onCreate={startNewProduct} /> : (
                  <>
                    <div className="table-scroll">
                      <table className="product-table">
                        <thead><tr><th>PRODUCT</th><th>SKU</th><th>CATEGORY</th><th>UNIT PRICE</th><th>STATUS</th><th><span className="sr-only">Actions</span></th></tr></thead>
                        <tbody>{products.map((product) => <tr key={product.id}>
                          <td><div className="product-cell"><span className="product-thumb">{product.name.slice(0, 1).toUpperCase()}</span><span><strong>{product.name}</strong><small>{product.description || product.unit_code}</small></span></div></td>
                          <td><span className="sku">{product.sku}</span></td>
                          <td><span className="category-chip">{categoryById.get(product.category_id)?.name ?? "Uncategorized"}</span></td>
                          <td><strong className="price">{formatPrice(product.unit_price, product.currency_code)}</strong><small className="unit-label"> / {product.unit_code}</small></td>
                          <td><span className="status-pill"><i /> Active</span></td>
                          <td><div className="row-actions">{canManageProducts && <button className="icon-button" aria-label={`Edit ${product.name}`} title="Edit product" onClick={() => startEditProduct(product)}>✎</button>}{canManageProducts && <button className="icon-button danger-text" aria-label={`Archive ${product.name}`} title="Archive product" disabled={busy} onClick={() => void handleArchiveProduct(product)}>▱</button>}</div></td>
                        </tr>)}</tbody>
                      </table>
                    </div>
                    <div className="mobile-product-list">{products.map((product) => <article className="mobile-product-card" key={product.id}>
                      <div className="mobile-product-top"><span className="product-thumb">{product.name.slice(0, 1).toUpperCase()}</span><div className="mobile-product-info"><strong>{product.name}</strong><small>{product.sku}</small></div><span className="status-pill"><i /> Active</span></div>
                      <div className="mobile-product-meta"><span>{categoryById.get(product.category_id)?.name ?? "Uncategorized"}</span><strong>{formatPrice(product.unit_price, product.currency_code)} <small>/ {product.unit_code}</small></strong></div>
                      {canManageProducts && <div className="mobile-product-actions"><button className="button secondary" onClick={() => startEditProduct(product)}>Edit</button><button className="button secondary danger-text" disabled={busy} onClick={() => void handleArchiveProduct(product)}>Archive</button></div>}
                    </article>)}</div>
                    <div className="pagination"><span>Showing <strong>{productPage?.total_items ? Math.min((page - 1) * 20 + 1, productPage.total_items) : 0}–{Math.min(page * 20, productPage?.total_items ?? 0)}</strong> of <strong>{productPage?.total_items ?? 0}</strong> products</span><div><button className="button secondary page-button" disabled={page <= 1 || busy} onClick={() => setPage((value) => value - 1)}>← <span>Previous</span></button><button className="button secondary page-button" disabled={page >= (productPage?.total_pages ?? 0) || busy} onClick={() => setPage((value) => value + 1)}><span>Next</span> →</button></div></div>
                  </>
                )}
              </section>
            </>
          ) : (
            <section className="panel category-panel" aria-labelledby="category-list-heading">
              <div className="panel-heading"><div><h2 id="category-list-heading">Product categories</h2><p>Categories help staff find products faster.</p></div></div>
              {loading ? <LoadingState label="Loading categories…" /> : categories.length === 0 ? <EmptyState search="" canManage={canManageCategories} onCreate={startNewCategory} noun="categories" /> : <div className="category-grid">{categories.map((category) => <article className="category-card" key={category.id}>
                <span className="category-card-icon">◇</span><div className="category-card-copy"><h3>{category.name}</h3><p>{category.description || "No description added"}</p>{category.parent_category_id && <small>Subcategory of {categoryById.get(category.parent_category_id)?.name ?? "another category"}</small>}</div>
                {canManageCategories && <div className="category-actions"><button className="icon-button" aria-label={`Edit ${category.name}`} onClick={() => startEditCategory(category)}>✎</button><button className="icon-button danger-text" aria-label={`Archive ${category.name}`} disabled={busy} onClick={() => void handleArchiveCategory(category)}>•••</button></div>}
              </article>)}</div>}
            </section>
          )}
        </section>
      </main>

      {productEditorOpen && <div className="editor-backdrop" role="presentation" onKeyDown={handleEditorKeyDown} onMouseDown={(event) => { if (event.target === event.currentTarget) setProductEditorOpen(false); }}>
        <section className="editor-panel" role="dialog" aria-modal="true" aria-labelledby="product-editor-title">
          <div className="editor-heading"><div><p className="eyebrow">CATALOG ITEM</p><h2 id="product-editor-title">{editingProduct ? "Edit product" : "Add a product"}</h2></div><button className="icon-button close-button" aria-label="Close editor" onClick={() => setProductEditorOpen(false)}>×</button></div>
          <p className="editor-description">Product details identify the item. Warehouse quantities are recorded separately through inventory movements.</p>
          <form className="editor-form" onSubmit={(event) => void submitProduct(event)}>
            <label htmlFor="product-name">Product name <span>*</span></label><input id="product-name" autoFocus required maxLength={200} value={productForm.name} onChange={(event) => setProductForm({ ...productForm, name: event.target.value })} placeholder="e.g. Wireless Keyboard" />
            <div className="form-grid"><div><label htmlFor="product-sku">SKU <span>*</span></label><input id="product-sku" required maxLength={64} pattern="[A-Za-z0-9][A-Za-z0-9._/-]{0,63}" value={productForm.sku} onChange={(event) => setProductForm({ ...productForm, sku: event.target.value })} placeholder="e.g. KEY-104" /></div><div><label htmlFor="product-category">Category <span>*</span></label><select id="product-category" required value={productForm.category_id || ""} onChange={(event) => setProductForm({ ...productForm, category_id: Number(event.target.value) })}><option value="" disabled>Select category</option>{categories.map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}</select></div></div>
            <label htmlFor="product-description">Description</label><textarea id="product-description" rows={3} maxLength={10000} value={productForm.description} onChange={(event) => setProductForm({ ...productForm, description: event.target.value })} placeholder="Add a short product description" />
            <div className="form-grid"><div><label htmlFor="product-price">Unit price <span>*</span></label><div className="input-affix"><span>BDT</span><input id="product-price" inputMode="decimal" required pattern="[0-9]{1,10}(\.[0-9]{1,2})?" value={productForm.unit_price} onChange={(event) => setProductForm({ ...productForm, unit_price: event.target.value })} placeholder="0.00" /></div></div><div><label htmlFor="product-unit">Unit of measure <span>*</span></label><select id="product-unit" value={productForm.unit_code} onChange={(event) => setProductForm({ ...productForm, unit_code: event.target.value })}>{["each", "box", "kg", "g", "l", "ml", "m", "cm"].map((unit) => <option key={unit} value={unit}>{unit}</option>)}</select></div></div>
            {error && <p className="notice error" role="alert">{error}</p>}
            <div className="editor-actions"><button type="button" className="button secondary" disabled={busy} onClick={() => setProductEditorOpen(false)}>Cancel</button><button type="submit" className="button primary" disabled={busy || categories.length === 0}>{busy ? "Saving…" : editingProduct ? "Save changes" : "Create product"}</button></div>
          </form>
        </section>
      </div>}

      {categoryEditorOpen && <div className="editor-backdrop" role="presentation" onKeyDown={handleEditorKeyDown} onMouseDown={(event) => { if (event.target === event.currentTarget) setCategoryEditorOpen(false); }}>
        <section className="editor-panel compact-editor" role="dialog" aria-modal="true" aria-labelledby="category-editor-title">
          <div className="editor-heading"><div><p className="eyebrow">PRODUCT ORGANIZATION</p><h2 id="category-editor-title">{editingCategory ? "Edit category" : "Add a category"}</h2></div><button className="icon-button close-button" aria-label="Close editor" onClick={() => setCategoryEditorOpen(false)}>×</button></div>
          <form className="editor-form" onSubmit={(event) => void submitCategory(event)}>
            <label htmlFor="category-name">Category name <span>*</span></label><input id="category-name" autoFocus required maxLength={120} value={categoryForm.name} onChange={(event) => setCategoryForm({ ...categoryForm, name: event.target.value })} placeholder="e.g. Electronics" />
            <label htmlFor="category-description">Description</label><textarea id="category-description" rows={3} maxLength={2000} value={categoryForm.description} onChange={(event) => setCategoryForm({ ...categoryForm, description: event.target.value })} placeholder="What belongs in this category?" />
            <label htmlFor="category-parent">Parent category</label><select id="category-parent" value={categoryForm.parent_category_id ?? ""} onChange={(event) => setCategoryForm({ ...categoryForm, parent_category_id: event.target.value ? Number(event.target.value) : null })}><option value="">None</option>{categories.filter((category) => category.id !== editingCategory?.id).map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}</select>
            {error && <p className="notice error" role="alert">{error}</p>}
            <div className="editor-actions"><button type="button" className="button secondary" disabled={busy} onClick={() => setCategoryEditorOpen(false)}>Cancel</button><button type="submit" className="button primary" disabled={busy}>{busy ? "Saving…" : editingCategory ? "Save changes" : "Create category"}</button></div>
          </form>
        </section>
      </div>}

      <nav className="mobile-nav" aria-label="Mobile navigation"><button className={activeSection === "products" ? "active" : ""} onClick={() => setActiveSection("products")}><span>▦</span>Products</button><button className={activeSection === "categories" ? "active" : ""} onClick={() => setActiveSection("categories")}><span>◇</span>Categories</button>{canUseInventory && <button className={activeSection === "inventory" ? "active" : ""} onClick={() => setActiveSection("inventory")}><span>▤</span>Inventory</button>}{isAdmin && <button className={activeSection === "admin" ? "active" : ""} onClick={() => setActiveSection("admin")}><span>♙</span>Team</button>}<button onClick={() => void onLogout()}><span>↪</span>Sign out</button></nav>
    </div>
  );
}

function LoadingState({ label }: { label: string }) {
  return <div className="loading-state" role="status"><span className="spinner" />{label}</div>;
}

function EmptyState({ search, canManage, onCreate, noun = "products" }: { search: string; canManage: boolean; onCreate: () => void; noun?: string }) {
  const noMatches = search.trim().length > 0;
  return <div className="empty-state"><span className="empty-icon">{noMatches ? "⌕" : "▦"}</span><h3>{noMatches ? "No matches found" : `No ${noun} yet`}</h3><p>{noMatches ? "Try a different search term or clear your filters." : "Your catalog is ready for its first entry."}</p>{canManage && !noMatches && <button className="button primary" onClick={onCreate}>＋ Add {noun === "categories" ? "category" : "product"}</button>}</div>;
}

function formatPrice(value: string, currencyCode: string): string {
  const amount = Number(value);
  if (!Number.isFinite(amount)) return `${currencyCode} ${value}`;
  return new Intl.NumberFormat("en-BD", { style: "currency", currency: currencyCode, minimumFractionDigits: 2 }).format(amount);
}

function roleLabel(role: string): string {
  if (role === "admin") return "Administrator";
  if (role === "normal_user") return "Standard user";
  return role.charAt(0).toUpperCase() + role.slice(1);
}

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message) return error.message;
  return fallback;
}
