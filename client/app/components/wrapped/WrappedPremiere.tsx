import { LockKeyhole } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link, useRevalidator } from "react-router";
import { fetchWrappedPremiere, overrideWrappedPremiere, type WrappedPremiere } from "api/wrappedPremiere";

export function WrappedPremiereScreen({ premiere, standalone = false }: { premiere: WrappedPremiere; standalone?: boolean }) {
  const { revalidate } = useRevalidator();
  const [status, setStatus] = useState(premiere);
  const [left, setLeft] = useState(0);
  const [confirmation, setConfirmation] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const earlyButton = useRef<HTMLButtonElement>(null);
  const warning = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (confirmation) warning.current?.focus();
  }, [confirmation]);
  useEffect(() => setStatus(premiere), [premiere]);

  useEffect(() => {
    const received = performance.now();
    const duration = Date.parse(status.unlock_at ?? "") - Date.parse(status.server_time);
    const tick = () => setLeft(Math.max(0, Math.ceil((duration - (performance.now() - received)) / 1000)));
    tick();
    const timer = window.setInterval(tick, 1000);
    return () => window.clearInterval(timer);
  }, [status]);

  useEffect(() => {
    const controller = new AbortController();
    let pending = false;
    async function sync() {
      if (pending) return;
      pending = true;
      try {
        const state = await fetchWrappedPremiere(controller.signal);
        if (controller.signal.aborted) return;
        if (state.locked) setStatus(state);
        else void revalidate();
      } catch {
        // The locked view remains in place until the server confirms access.
      } finally {
        pending = false;
      }
    }
    void sync();
    const timer = window.setInterval(() => void sync(), 15_000);
    window.addEventListener("focus", sync);
    return () => {
      controller.abort();
      window.clearInterval(timer);
      window.removeEventListener("focus", sync);
    };
  }, [revalidate]);

  const unlock = status.unlock_at && new Intl.DateTimeFormat(undefined, {
    dateStyle: "full", timeStyle: "short", hourCycle: "h23", timeZone: status.timezone,
  }).format(new Date(status.unlock_at));
  const days = Math.floor(left / 86400);
  const clock = [Math.floor(left / 3600) % 24, Math.floor(left / 60) % 60, left % 60]
    .map(part => String(part).padStart(2, "0")).join(":");

  async function openEarly() {
    setBusy(true);
    setError("");
    try {
      await overrideWrappedPremiere(status.year);
      await revalidate();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Couldn’t open Wrapped early.");
    } finally {
      setBusy(false);
    }
  }

  const Heading = standalone ? "h1" : "h2";
  return <section className="wrapped-stage wrapped-premiere" data-theme="intro" aria-labelledby="wrapped-premiere-title">
    <LockKeyhole aria-hidden="true" size={36} />
    <p className="wrapped-kicker">Premiere locked</p>
    <Heading id="wrapped-premiere-title" className="wrapped-title">{status.year} Wrapped</Heading>
    <p>Opens {unlock} · {status.timezone}</p>
    <p className="wrapped-premiere-countdown" role="timer" aria-label="Time until premiere">
      {left ? <>{days > 0 && <>{days}d </>}{clock}</> : "Checking premiere availability…"}
    </p>
    <div className="flex flex-wrap gap-2">
      {standalone && <Link to="/wrapped/studio" className="wrapped-action">Browse earlier years</Link>}
      {status.can_override && <button ref={earlyButton} type="button" className="wrapped-action"
        aria-expanded={confirmation} onClick={() => setConfirmation(true)}>Open early…</button>}
    </div>
    {confirmation && status.can_override && <div className="space-y-3">
      <p ref={warning} tabIndex={-1}>Opening early will reveal spoilers for your {status.year} recap in this session.</p>
      <div className="flex flex-wrap gap-2">
        <button type="button" className="wrapped-action" disabled={busy} onClick={() => void openEarly()}>Show spoilers and open</button>
        <button type="button" className="wrapped-action" disabled={busy} onClick={() => {
          setConfirmation(false);
          earlyButton.current?.focus();
        }}>Cancel</button>
      </div>
      {error && <p role="alert">{error}</p>}
    </div>}
  </section>;
}
