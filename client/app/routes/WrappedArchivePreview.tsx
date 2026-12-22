import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { analyticsSources, durationLabels, durationModes, type AnalyticsSource, type DurationMode } from "api/analytics";
import {
  deletePersonalWrapped, discardPersonalWrappedPreview, listPersonalWrapped, personalEditionURL, previewPersonalWrapped, savePersonalWrapped,
  type PersonalWrappedOptions, type PersonalWrappedPreview,
} from "api/wrappedPersonalArchive";
import { browserTimezone, downloadWrappedJSON, wrappedJSONName } from "api/wrappedArchive";
import { useAppContext } from "~/providers/AppProvider";
import { formatListeningDuration } from "~/utils/formatListeningDuration";

const sourceNames: Record<AnalyticsSource, string> = {
  navidrome: "Navidrome", spotify: "Spotify", unknown: "Unclassified",
};
const sourceLabel = (sources: AnalyticsSource[]) =>
  sources.length ? sources.map(source => sourceNames[source]).join(" + ") : "Personal all-recorded";

export function clientLoader() {
  if (!import.meta.env.DEV) throw new Response("Not found", { status: 404 });
  return null;
}

export default function WrappedArchivePreview() {
  const { user } = useAppContext();
  return <main className="w-full max-w-4xl space-y-5 p-4 md:p-8">
    <h1 className="text-2xl font-semibold">Wrapped Archive Preview</h1>
    {user ? <PersonalArchives key={user.id} account={user.id} /> : <p>Sign in to review and save a personal edition.</p>}
  </main>;
}

function PersonalArchives({ account }: { account: number }) {
  const year = new Date().getFullYear();
  const [sources, setSources] = useState<AnalyticsSource[]>([]);
  const [mode, setMode] = useState<DurationMode>("estimated");
  const [preview, setPreview] = useState<PersonalWrappedPreview>();
  const [name, setName] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const queryClient = useQueryClient();
  const queryKey = ["personal-wrapped-editions", account];
  const editions = useQuery({ queryKey, queryFn: ({ signal }) => listPersonalWrapped(signal) });
  const refresh = () => queryClient.invalidateQueries({ queryKey });
  const generation = useMutation({
    mutationFn: (options: PersonalWrappedOptions) => previewPersonalWrapped(options, browserTimezone()),
    onSuccess: (value) => {
      setPreview(value);
      setName(`${value.report.period.year} · ${sourceLabel(value.report.sources)}`);
      setNotice("Preview ready to review.");
    },
    onError: showError,
  });
  const save = useMutation({
    mutationFn: ({ reference, title }: { reference: string; title: string }) => savePersonalWrapped(reference, title),
    onSuccess: (edition) => {
      setPreview(undefined);
      setNotice(`Saved ${edition.name}.`);
      return refresh();
    },
    onError: showError,
  });
  const remove = useMutation({
    mutationFn: ({ id, staged }: { id: string; staged: boolean }) =>
      staged ? discardPersonalWrappedPreview(id) : deletePersonalWrapped(id),
    onSuccess: (_, { staged }) => {
      if (staged) setPreview(undefined);
      setNotice("Removed.");
      return refresh();
    },
    onError: showError,
  });
  const busy = generation.isPending || save.isPending || remove.isPending;

  function showError(failure: Error) {
    setError(failure.message);
  }

  function generate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setNotice("");
    const filters = new FormData(event.currentTarget);
    generation.mutate({ year: Number(filters.get("year")), rank_by: filters.get("rank_by") === "time" ? "time" : "plays",
      sources, duration_mode: mode });
  }

  function confirmSave(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!preview) return;
    setError("");
    setNotice("");
    save.mutate({ reference: preview.reference, title: name });
  }

  function discard(id: string, staged: boolean) {
    setError("");
    setNotice("");
    remove.mutate({ id, staged });
  }

  return <>
    <form onSubmit={generate} className="card space-y-4 p-4">
      <fieldset disabled={busy || !!preview} className="flex flex-wrap gap-3">
        <legend className="font-semibold">Preview settings</legend>
        <label>Year <input name="year" type="number" min="1" max={year} defaultValue={year} required /></label>
        <label>Rank by <select name="rank_by"><option value="plays">Plays</option><option value="time">Listening time</option></select></label>
        <label>Duration <select value={mode} onChange={event => setMode(event.target.value as DurationMode)}>
          {durationModes.map(value => <option key={value} value={value}>{durationLabels[value]}</option>)}
        </select></label>
        <fieldset className="flex flex-wrap gap-3">
          <legend>Sources</legend>
          {analyticsSources.map(source => <label key={source}>
            <input type="checkbox" checked={sources.includes(source)} onChange={event => {
              setSources(event.target.checked ? [...sources, source] : sources.filter(value => value !== source));
            }} /> {sourceNames[source]}
          </label>)}
        </fieldset>
        <p className="w-full text-sm">No sources selected uses all of your recorded listens.</p>
        <button className="large-button" type="submit">Generate preview</button>
      </fieldset>
    </form>
    <p role="status">{generation.isPending ? "Generating preview…" : save.isPending ? "Saving edition…" : notice}</p>
    {error && <p role="alert">{error}</p>}
    {preview && <section className="card space-y-3 p-4" aria-label="Generated report">
      <h2 className="font-semibold">{preview.report.period.year} · {sourceLabel(preview.report.sources)}</h2>
      <p>{preview.report.totals.plays.toLocaleString()} plays · {durationLabels[preview.report.duration.mode]} time {formatListeningDuration(preview.report.duration.selected_ms)}</p>
      <p>{preview.report.duration.measured_events.toLocaleString()} of {preview.report.duration.events.toLocaleString()} plays measured</p>
      <p>Exclusive cutoff {preview.report.generation.cutoff_exclusive} · {preview.report.period.timezone}</p>
      <p>Preview expires at {new Date(preview.expires_at).toLocaleTimeString()}.</p>
      <button type="button" className="underline" onClick={() => downloadWrappedJSON(preview.report, wrappedJSONName(preview.report))}>Download preview JSON</button>
      <form onSubmit={confirmSave} className="flex flex-wrap items-center gap-3">
        <label>Edition name <input value={name} onChange={event => setName(event.target.value)} required maxLength={100} /></label>
        <button type="submit" className="large-button" disabled={busy}>Save this preview</button>
        <button type="button" className="underline" disabled={busy} onClick={() => discard(preview.reference, true)}>Discard preview</button>
      </form>
    </section>}
    <section className="card space-y-3 p-4">
      <h2 className="font-semibold">Saved personal editions</h2>
      {editions.isPending && <p>Loading editions…</p>}
      {editions.isError && <p role="alert">{editions.error.message}</p>}
      {editions.data?.length === 0 && <p>No personal editions saved.</p>}
      <ul className="space-y-2">
        {editions.data?.map(edition => <li key={edition.id} className="flex flex-wrap items-center gap-3">
          <span>{edition.name} · {sourceLabel(edition.selected_sources)} · {durationLabels[edition.duration_mode]}</span>
          <a className="underline" href={personalEditionURL(edition.id)} target="_blank" rel="noreferrer">Open edition JSON</a>
          <button type="button" className="underline" disabled={busy} onClick={() => {
            if (window.confirm(`Delete “${edition.name}”?`)) discard(edition.id, false);
          }}>Delete</button>
        </li>)}
      </ul>
    </section>
  </>;
}
