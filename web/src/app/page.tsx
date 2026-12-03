"use client";

import { useCallback, useEffect, useState } from "react";
import { CatalogWorkspace } from "@/components/catalog-workspace";
import { SignIn } from "@/components/sign-in";
import { clearSession, getProfile, logout, restoreSession, UserProfile } from "@/lib/api";

export default function Home() {
  const [profile, setProfile] = useState<UserProfile | null>(null);
  const [checkingSession, setCheckingSession] = useState(true);
  const [sessionMessage, setSessionMessage] = useState("");

  const loadProfile = useCallback(async () => {
    try {
      const currentProfile = await getProfile();
      setProfile(currentProfile);
      setSessionMessage("");
    } catch (error) {
      clearSession();
      throw error;
    }
  }, []);

  useEffect(() => {
    let mounted = true;
    restoreSession()
      .then(async (restored) => {
        if (restored) {
          const currentProfile = await getProfile();
          if (mounted) setProfile(currentProfile);
        }
      })
      .catch(() => {
        clearSession();
        if (mounted) setSessionMessage("Your session ended. Sign in again to continue.");
      })
      .finally(() => {
        if (mounted) setCheckingSession(false);
      });
    return () => {
      mounted = false;
    };
  }, []);

  useEffect(() => {
    function handleSessionExpired() {
      clearSession();
      setProfile(null);
      setSessionMessage("Your session ended. Sign in again to continue.");
    }
    window.addEventListener("gomarket:session-expired", handleSessionExpired);
    return () => window.removeEventListener("gomarket:session-expired", handleSessionExpired);
  }, []);

  async function handleLogout() {
    try {
      await logout();
      setSessionMessage("You have signed out.");
    } catch {
      setSessionMessage("Signed out locally. The server could not confirm session revocation.");
    } finally {
      clearSession();
      setProfile(null);
    }
  }

  if (checkingSession) {
    return <main className="boot-screen"><span className="brand-mark">G</span><span className="spinner" /><p>Restoring your workspace…</p></main>;
  }

  if (!profile) {
    return <SignIn onSignedIn={loadProfile} statusMessage={sessionMessage} />;
  }

  return <CatalogWorkspace profile={profile} onLogout={handleLogout} />;
}
