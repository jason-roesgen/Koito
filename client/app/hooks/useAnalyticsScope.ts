import type { User } from "api/api";
import { useEffect, useState } from "react";
import { analyticsChoice, analyticsChoices, readDurationMode, type AnalyticsChoice, type DurationMode } from "api/analytics";

const legacy = analyticsChoices[0];

type ScopeState = { identity: string; key: string; current: AnalyticsChoice; preferred: AnalyticsChoice; duration: DurationMode; preferredDuration: DurationMode };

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
      let preferredDuration: DurationMode = "estimated";
      let duration: DurationMode | undefined;
      try {
        preferred = analyticsChoice(localStorage.getItem(key)) ?? legacy;
        current = analyticsChoice(sessionStorage.getItem(key));
        preferredDuration = readDurationMode(localStorage.getItem(key + ".duration")) ?? "estimated";
        duration = readDurationMode(sessionStorage.getItem(key + ".duration"));
      } catch { /* Scoped analytics can still be selected without web storage. */ }
      if (!controller.signal.aborted) {
        setFailed(undefined);
        setSaved({ identity, key, current: current ?? preferred, preferred, duration: duration ?? preferredDuration, preferredDuration });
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
    setSaved(previous => previous?.key === state.key ? { ...previous, current } : previous);
    try { sessionStorage.setItem(state.key, current.id); } catch { /* In-memory selection. */ }
  }

  function saveDefault() {
    if (!state) return;
    // Keep the tab selection separate from the durable browser default.
    try {
      localStorage.setItem(state.key, state.current.id);
      setSaved(previous => previous?.key === state.key ? { ...previous, preferred: state.current } : previous);
      return true;
    } catch {
      return false;
    }
  }

  function selectDuration(value: string) {
    const duration = readDurationMode(value);
    if (!state || !duration) return;
    setSaved(previous => previous?.key === state.key ? { ...previous, duration } : previous);
    try { sessionStorage.setItem(state.key + ".duration", duration); } catch { /* In-memory selection. */ }
  }

  function saveDurationDefault() {
    if (!state) return;
    try {
      localStorage.setItem(state.key + ".duration", state.duration);
      setSaved(previous => previous?.key === state.key ? { ...previous, preferredDuration: state.duration } : previous);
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
    duration: state?.duration ?? "estimated", preferredDuration: state?.preferredDuration ?? "estimated",
    selectDuration, saveDurationDefault,
  };
}
