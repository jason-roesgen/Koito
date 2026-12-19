import type { User } from "api/api";
import { useEffect, useState } from "react";
import { analyticsChoice, analyticsChoices, type AnalyticsChoice } from "api/analytics";

const legacy = analyticsChoices[0];

type ScopeState = { identity: string; key: string; current: AnalyticsChoice; preferred: AnalyticsChoice };

export function useAnalyticsScope(user: User | null | undefined) {
  const demo = import.meta.env.DEV && import.meta.env.VITE_KOITO_DEMO === "true";
  const identity = demo ? "demo" : user ? JSON.stringify([user.id, user.username]) : null;
  const [saved, setSaved] = useState<ScopeState>();
  const [failed, setFailed] = useState<string>();

  useEffect(() => {
    if (!identity) return;
    const controller = new AbortController();
    async function load(identity: string) {
      let suffix = "demo";
      if (!demo) {
        const response = await fetch("/apis/web/v1/analytics/preference-key", {
          signal: controller.signal, cache: "no-store",
        });
        if (!response.ok) throw new Error("Analytics preferences unavailable");
        const data = await response.json();
        if (typeof data.key !== "string" || !/^[a-f0-9]{64}$/.test(data.key)) {
          throw new Error("Invalid analytics preference key");
        }
        suffix = `account.${data.key}`;
      }
      const key = `koito.analytics.v1.${suffix}`;
      let preferred: AnalyticsChoice = legacy;
      let current: AnalyticsChoice | undefined;
      try {
        preferred = analyticsChoice(localStorage.getItem(key)) ?? legacy;
        current = analyticsChoice(sessionStorage.getItem(key));
      } catch { /* Scoped analytics can still be selected without web storage. */ }
      if (!controller.signal.aborted) {
        setFailed(undefined);
        setSaved({ identity, key, current: current ?? preferred, preferred });
      }
    }
    void load(identity).catch(() => {
      if (!controller.signal.aborted) setFailed(identity);
    });
    return () => controller.abort();
  }, [demo, identity]);

  const state = saved && saved.identity === identity ? saved : undefined;
  function select(id: string) {
    const current = analyticsChoice(id);
    if (!state || !current) return;
    setSaved({ ...state, current });
    try { sessionStorage.setItem(state.key, current.id); } catch { /* In-memory selection. */ }
  }

  function saveDefault() {
    if (!state) return;
    // Keep the tab selection separate from the durable browser default.
    try {
      localStorage.setItem(state.key, state.current.id);
      setSaved({ ...state, preferred: state.current });
      return true;
    } catch {
      return false;
    }
  }

  return {
    key: state?.key, ready: !identity || state !== undefined || failed === identity,
    unavailable: identity !== null && failed === identity,
    current: state?.current ?? legacy, preferred: state?.preferred ?? legacy,
    select, saveDefault,
  };
}
