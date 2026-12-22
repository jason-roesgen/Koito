import { SpotifyImportPreview } from "./SpotifyImportPreview";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleHelp, Music2, Server } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { AsyncButton } from "../AsyncButton";
import {
  confirmListeningSources,
  loadListeningSources,
  previewListeningSources,
  saveListeningConnection,
  type ListeningSource,
  type SourceActivity,
  type SourceConnection,
  type SourceGroup,
  type SourcePreview,
} from "api/listeningSources";

const names: Record<ListeningSource, string> = { navidrome: "Navidrome", spotify: "Spotify", unknown: "Unknown" };
const sourceStyles = {
  navidrome: { Icon: Server, text: "text-(--color-info)", fill: "bg-(--color-info)" },
  spotify: { Icon: Music2, text: "text-(--color-success)", fill: "bg-(--color-success)" },
  unknown: { Icon: CircleHelp, text: "text-(--color-fg-tertiary)", fill: "bg-(--color-fg-tertiary)" },
};
const count = (value: number) => value.toLocaleString();
const percent = (n: number, total: number) => total > 0
  ? new Intl.NumberFormat(undefined, { style: "percent", maximumFractionDigits: 1 }).format(n / total)
  : "—";
const date = (epoch: number | null) => epoch === null
  ? "—"
  : new Date(epoch * 1000).toLocaleDateString();
const range = (activity: SourceActivity) => activity.first === activity.latest
  ? date(activity.first)
  : date(activity.first) + " – " + date(activity.latest);
const fieldClass = "rounded-md border bg px-2 py-2 max-w-full";

function ClientLabel({ client, client_truncated, id }: SourceGroup) {
  return client === "" ? <span className="italic">Empty client label</span>
    : <span className="wrap-anywhere whitespace-pre-wrap">{client}{client_truncated && `… (group ${id.split(":")[0]})`}</span>;
}

function SourceConfirmation({
  preview, busy, onCancel, onConfirm,
}: {
  preview: SourcePreview;
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const current = dialog.current;
    current?.showModal();
    cancel.current?.focus();
    return () => { current?.close(); };
  }, []);
  return (
    <dialog ref={dialog} aria-labelledby="source-confirm-title" aria-describedby="source-confirm-description"
      onKeyDown={e => { if (e.key === "Escape") e.stopPropagation(); }}
      onCancel={e => { e.preventDefault(); if (!busy) onCancel(); }}
      className="m-auto max-h-[80vh] w-[calc(100%-2rem)] max-w-lg overflow-y-auto rounded-(--border-radius) border bg-secondary p-5 text-(--color-fg) backdrop:bg-black/65">
      <h3 id="source-confirm-title" className="text-xl font-semibold">Review classification</h3>
      <p id="source-confirm-description" className="my-3">
        Assign {count(preview.plays)} {preview.plays === 1 ? "play" : "plays"} to <strong>{names[preview.destination]}</strong> · {range(preview)}.
        This changes grouping for future analytics. Your listening events and all-recorded totals are kept.
      </p>
      <ul className="space-y-2">
        {preview.groups.map(group => <li key={group.id} className="rounded-md border p-2">
          <ClientLabel {...group} />
          <span className="block text-(--color-fg-tertiary)">{names[group.source]} → {names[preview.destination]} · {count(group.plays)} plays · {range(group)}</span>
        </li>)}
      </ul>
      {preview.groups_more && <p className="mt-2">Additional client groups are included in the total.</p>}
      <p className="my-3 text-(--color-fg-tertiary)">The preview expires after five minutes. If its events change, review a fresh preview.</p>
      <div className="flex flex-wrap items-center gap-2">
        <button ref={cancel} type="button" disabled={busy} className="default" onClick={onCancel}>Cancel</button>
        <AsyncButton loading={busy} disabled={busy} onClick={onConfirm}>Confirm assignment</AsyncButton>
      </div>
    </dialog>
  );
}

export default function ListeningSources({ owner, demo }: { owner?: number; demo: boolean }) {
  const [page, setPage] = useState(1);
  const [mode, setMode] = useState<"groups" | "unclassified">("groups");
  const [destination, setDestination] = useState<ListeningSource>("navidrome");
  const [selected, setSelected] = useState<SourceGroup[]>([]);
  const [drafts, setDrafts] = useState<Record<number, { source: SourceConnection["source"]; revision: string }>>({});
  const [preview, setPreview] = useState<SourcePreview>();
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const previewButton = useRef<HTMLButtonElement>(null);
  const confirmationStatus = useRef<HTMLParagraphElement>(null);
  const [assignmentResult, setAssignmentResult] = useState("");
  useEffect(() => {
    if (assignmentResult) confirmationStatus.current?.focus();
  }, [assignmentResult]);
  const queryClient = useQueryClient();
  const overviewKey = ["listening-sources", owner ?? "demo"];
  const overview = useQuery({
    queryKey: [...overviewKey, page],
    queryFn: ({ signal }) => loadListeningSources(page, signal),
    retry: false,
  });
  const showError = (err: Error) => { setNotice(""); setError(err.message); };
  const closePreview = () => {
    setPreview(undefined);
    requestAnimationFrame(() => previewButton.current?.focus());
  };
  const prepare = useMutation({
    mutationFn: previewListeningSources,
    onMutate: () => { setError(""); setNotice(""); setAssignmentResult(""); },
    onSuccess: setPreview,
    onError: async err => {
      showError(err);
      setSelected([]);
      await queryClient.invalidateQueries({ queryKey: overviewKey });
    },
  });
  const confirm = useMutation({
    mutationFn: confirmListeningSources,
    onSuccess: async ({ updated }) => {
      setPreview(undefined);
      setSelected([]);
      setPage(1);
      setAssignmentResult(`${count(updated)} ${updated === 1 ? "play" : "plays"} updated.`);
      await queryClient.invalidateQueries({ queryKey: overviewKey });
    },
    onError: async err => {
      closePreview();
      setSelected([]);
      showError(err);
      await queryClient.invalidateQueries({ queryKey: overviewKey });
    },
  });
  const connection = useMutation({
    mutationFn: ({ id, source, revision }: { id: number; source: SourceConnection["source"]; revision: string }) =>
      saveListeningConnection(id, source, revision),
    onMutate: () => { setError(""); setNotice(""); setAssignmentResult(""); },
    onSuccess: async (_, { id }) => {
      setDrafts(values => {
        const next = { ...values };
        delete next[id];
        return next;
      });
      setNotice("Connection attribution saved for future listens.");
      await queryClient.invalidateQueries({ queryKey: overviewKey });
    },
    onError: async (err, { id }) => {
      setDrafts(values => Object.fromEntries(Object.entries(values).filter(([key]) => Number(key) !== id)));
      showError(err);
      await queryClient.invalidateQueries({ queryKey: overviewKey });
    },
  });

  const data = overview.data;
  const unknownCount = data?.sources.find(item => item.source === "unknown")?.plays ?? 0;
  const busy = prepare.isPending || confirm.isPending || connection.isPending;

  return (
    <section className="space-y-5 pb-4 text-sm">
      <header>
        <h2 className="text-2xl font-semibold">Listening Sources</h2>
        <p className="mt-1 text-(--color-fg-tertiary)">Review where your plays came from and assign a source to existing history.</p>
        {demo && <p className="mt-2 text-(--color-info)">Demo changes are simulated and reset when the demo server restarts.</p>}
      </header>
      {overview.isPending && <p role="status">Loading listening sources…</p>}
      {overview.isError && <div role="alert" className="space-y-2">
        <p>{overview.error.message}</p>
        <button className="default" type="button" onClick={() => overview.refetch()}>Retry</button>
      </div>}
      {error && <p role="alert">{error}</p>}
      {notice && <p role="status">{notice}</p>}
      {assignmentResult && <p role="status" tabIndex={-1} ref={confirmationStatus}>{assignmentResult}</p>}

      {data && <>
        <ul aria-label="Listening source totals" className="grid gap-2 sm:grid-cols-3">
          {data.sources.map(source => {
            const { Icon, text } = sourceStyles[source.source];
            return <li key={source.source} className="rounded-md border bg p-3 min-w-0">
              <h3 className="flex items-center gap-2 font-semibold"><Icon aria-hidden="true" className={text} size={16} />{names[source.source]}</h3>
              <p className="my-1 text-xl font-semibold">{count(source.plays)} <span className="text-sm font-normal">plays</span></p>
              <p>{percent(source.plays, data.total)} of history</p>
              <p>Measured-duration coverage · {percent(source.measured, source.plays)}</p>
              <p className="text-(--color-fg-tertiary)">{source.first === null ? "No recorded plays" : range(source)}</p>
              <p className="text-(--color-fg-tertiary)">
                {source.source === "unknown" ? "Unclassified"
                  : source.configured_keys ? `${count(source.configured_keys)} configured ${source.configured_keys === 1 ? "key" : "keys"}`
                    : source.plays ? "Historical data · no configured key" : "Unconfigured"}
              </p>
            </li>;
          })}
        </ul>
        {data.total > 0 && <div role="img"
          aria-label={`Share of recorded plays. ${data.sources.map(source => `${names[source.source]} ${percent(source.plays, data.total)}`).join(", ")}`}
          className="flex h-2 overflow-hidden rounded-full bg-secondary">
          {data.sources.map(source => <span key={source.source} aria-hidden="true"
            className={sourceStyles[source.source].fill} style={{ width: `${100 * source.plays / data.total}%` }} />)}
        </div>}
        <p className="text-(--color-fg-tertiary)">Measured-duration coverage is the share of recorded plays with a known measurement, including zero.</p>

        <section aria-labelledby="classify-sources-title" className="space-y-3">
          <h3 id="classify-sources-title" className="text-lg font-semibold">Classify history</h3>
          {data.total === 0 ? <p>No listening events have been recorded for this account.</p> : <>
            <fieldset disabled={busy} className="flex flex-wrap gap-x-4 gap-y-2">
              <legend className="mb-2 font-medium">Choose plays</legend>
              <label className="flex items-center gap-2">
                <input type="radio" name="source-mode" checked={mode === "groups"} onChange={() => setMode("groups")} />
                By client group
              </label>
              <label className="flex items-center gap-2">
                <input type="radio" name="source-mode" checked={mode === "unclassified"} onChange={() => {
                  setMode("unclassified");
                  if (destination === "unknown") setDestination("navidrome");
                }} />
                All unclassified ({count(unknownCount)})
              </label>
            </fieldset>
            <label className="flex flex-wrap items-center gap-2">
              Destination
              <select className={fieldClass} disabled={busy} value={destination} onChange={e => {
                const next = e.target.value as ListeningSource;
                setDestination(next);
                setSelected(groups => groups.filter(group => group.source !== next));
              }}>
                {Object.entries(names).filter(([source]) => mode === "groups" || source !== "unknown")
                  .map(([source, label]) => <option key={source} value={source}>{label}</option>)}
              </select>
            </label>
            {mode === "groups" && <>
              <p className="text-(--color-fg-tertiary)">Client labels come from submitted plays. Choose their source yourself.</p>
              <ul className="space-y-2">
                {data.groups.map(group => {
                  const chosen = selected.some(item => item.id === group.id);
                  return <li key={group.id}>
                    <label className="flex items-start gap-2 rounded-md border bg p-3">
                      <input type="checkbox" className="mt-1" checked={chosen}
                        disabled={busy || destination === group.source || (!chosen && selected.length === 32)}
                        onChange={() => setSelected(items => chosen
                          ? items.filter(item => item.id !== group.id)
                          : [...items, group])} />
                      <span className="min-w-0">
                        <ClientLabel {...group} />
                        <span className="block text-(--color-fg-tertiary)">{names[group.source]} · {count(group.plays)} plays · {range(group)}</span>
                      </span>
                    </label>
                  </li>;
                })}
              </ul>
              {(data.groups_more || page > 1) && <div className="flex flex-wrap items-center gap-2">
                <button className="default" type="button" disabled={page === 1 || busy} onClick={() => setPage(page - 1)}>Previous groups</button>
                <span>Page {page}</span>
                <button className="default" type="button" disabled={!data.groups_more || busy} onClick={() => setPage(page + 1)}>Next groups</button>
              </div>}
              <p role="status">{count(selected.length)} selected · up to 32 per preview</p>
            </>}
            <button className="default" ref={previewButton} type="button"
              disabled={busy || (mode === "groups" ? !selected.length : !unknownCount)}
              onClick={() => prepare.mutate({ mode, destination, groups: mode === "groups" ? selected.map(group => group.id) : undefined })}>
              {prepare.isPending ? "Preparing preview…" : "Preview assignment"}
            </button>
          </>}
        </section>
        <section className="space-y-2" aria-labelledby="source-connections-title">
          <h3 id="source-connections-title" className="text-lg font-semibold">ListenBrainz connections</h3>
          <p className="text-(--color-fg-tertiary)">Assign Navidrome only to keys you use for Navidrome. This affects new plays. Spotify history is imported separately.</p>
          {data.connections.length === 0 && <p>There are no API keys for this account. Create one from the API Keys tab.</p>}
          <ul className="space-y-2">
            {data.connections.map(key => {
              const source = drafts[key.id]?.source ?? key.source;
              return <li key={key.id} className="flex flex-wrap items-end gap-2 rounded-md border bg p-3">
                <label className="min-w-0 grow space-y-1">
                  <span className="block wrap-anywhere">{key.label || `API key #${key.id}`}</span>
                  <span className="block text-(--color-fg-tertiary)">Saved attribution · {key.source === "unknown" ? "Unconfigured" : names[key.source]}</span>
                  <select className={fieldClass} aria-label={`Source for ${key.label || `API key #${key.id}`}`} value={source} disabled={busy}
                    onChange={e => setDrafts(values => ({ ...values, [key.id]: { source: e.target.value as SourceConnection["source"], revision: key.revision } }))}>
                    <option value="unknown">Unconfigured</option>
                    <option value="navidrome">Navidrome</option>
                  </select>
                </label>
                <AsyncButton disabled={busy || source === key.source}
                  loading={connection.isPending && connection.variables?.id === key.id}
                  onClick={() => connection.mutate({ id: key.id, source, revision: drafts[key.id]?.revision ?? key.revision })}>Save connection</AsyncButton>
              </li>;
            })}
          </ul>
        </section>
      </>}
      <details className="space-y-3 rounded-md border bg-secondary p-3">
        <summary className="cursor-pointer font-semibold">Preview Spotify history</summary>
        <SpotifyImportPreview demo={demo} />
      </details>
      {preview && <SourceConfirmation preview={preview} busy={confirm.isPending} onCancel={closePreview}
        onConfirm={() => confirm.mutate(preview.preview_id)} />}
    </section>
  );
}
