"use client";

import { FormEvent, useState } from "react";
import { ApiError, login, register } from "@/lib/api";

interface SignInProps {
  onSignedIn: () => Promise<void>;
  statusMessage?: string;
}

export function SignIn({ onSignedIn, statusMessage }: SignInProps) {
  const [mode, setMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setMessage("");
    try {
      if (mode === "register") {
        await register(email, password);
        setMode("login");
        setPassword("");
        setMessage("Account created. Sign in to continue.");
        return;
      }
      await login(email, password);
      await onSignedIn();
    } catch (caught) {
      const apiError = caught as ApiError;
      setError(apiError.message || "Could not complete the request.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="auth-screen">
      <section className="auth-card" aria-labelledby="auth-heading">
        <div className="brand-lockup">
          <span className="brand-mark" aria-hidden="true">G</span>
          <span>GoMarket</span>
        </div>
        <p className="eyebrow">INVENTORY OPERATIONS</p>
        <h1 id="auth-heading">{mode === "login" ? "Welcome back" : "Create your account"}</h1>
        <p className="auth-copy">
          {mode === "login"
            ? "Sign in to manage your catalog and warehouse operations."
            : "Registration creates a standard account. An administrator can grant staff access."}
        </p>
        {statusMessage && <p className="notice success" role="status">{statusMessage}</p>}
        <form onSubmit={handleSubmit} className="auth-form">
          <label htmlFor="email">Email address</label>
          <input
            id="email"
            name="email"
            type="email"
            autoComplete="email"
            maxLength={320}
            required
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
          <label htmlFor="password">Password</label>
          <input
            id="password"
            name="password"
            type="password"
            autoComplete={mode === "login" ? "current-password" : "new-password"}
            minLength={12}
            maxLength={128}
            required
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          {message && <p className="notice success" role="status">{message}</p>}
          {error && <p className="notice error" role="alert">{error}</p>}
          <button className="button primary full-width" type="submit" disabled={busy}>
            {busy ? "Please wait…" : mode === "login" ? "Sign in" : "Create account"}
          </button>
        </form>
        <p className="auth-switch">
          {mode === "login" ? "New to GoMarket?" : "Already have an account?"}{" "}
          <button
            type="button"
            className="text-button"
            onClick={() => {
              setMode(mode === "login" ? "register" : "login");
              setError("");
              setMessage("");
            }}
          >
            {mode === "login" ? "Create an account" : "Sign in"}
          </button>
        </p>
      </section>
      <aside className="auth-aside" aria-label="GoMarket inventory features">
        <div className="aside-kicker"><span className="live-dot" /> BUILT FOR CONTROL</div>
        <h2>Know what you have.<br />Know where it came from.</h2>
        <p>Products, warehouse stock and traceable movements in one clear workspace.</p>
        <div className="aside-stat-row">
          <div><strong>01</strong><span>One source of truth</span></div>
          <div><strong>∞</strong><span>Traceable history</span></div>
        </div>
      </aside>
    </main>
  );
}
