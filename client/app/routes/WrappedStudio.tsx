import { useMemo, useState } from "react";
import { Disc3 } from "lucide-react";
import { data, Form, Link, redirect, useFetcher, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";
import type { WrappedYear } from "api/wrapped";
import { browserTimezone, downloadWrappedJSON, editionPath, loadWrappedView, wrappedJSONName, wrappedViewQuery, type WrappedEdition, type WrappedEditionDetail } from "api/wrappedArchive";
import { WrappedExports } from "~/components/wrapped/Exports";
import { durationLabel } from "~/components/wrapped/Highlights";
import { wrappedStudioGallery } from "~/utils/wrappedExport";
import { wrappedSongStories } from "~/utils/wrappedStories";
import { createWrappedChapters } from "./WrappedPage";

export async function clientLoader({ request }: LoaderFunctionArgs) {
  const [view, response] = await Promise.all([loadWrappedView(request), fetch(editionPath, { signal: request.signal })]);
  const editions: WrappedEdition[] = response.ok ? await response.json() : [];
  return { ...view, editions, archiveAvailable: response.ok, signInRequired: response.status === 401 };
}

export async function clientAction({ request }: ActionFunctionArgs) {
  const form = await request.formData();
  const intent = form.get("intent");
  const id = String(form.get("id") ?? "");
  const headers = { "Content-Type": "application/json" };
  let response: Response;
  if (intent === "create") {
    response = await fetch(`${editionPath}?tz=${encodeURIComponent(browserTimezone())}`, {
      method: "POST", headers, signal: request.signal,
      body: JSON.stringify({ name: form.get("name"), year: Number(form.get("year")), rank_by: form.get("rank_by") }),
    });
    if (response.ok) {
      const saved: WrappedEdition = await response.json();
      return redirect(`?edition=${encodeURIComponent(saved.id)}`);
    }
  } else if (id && (intent === "rename" || intent === "delete")) {
    response = await fetch(`${editionPath}/${encodeURIComponent(id)}`, {
      method: intent === "rename" ? "PATCH" : "DELETE", headers, signal: request.signal,
      body: intent === "rename" ? JSON.stringify({ name: form.get("name") }) : undefined,
    });
    if (response.ok) {
      const params = new URL(request.url).searchParams;
      if (intent === "delete" && params.get("edition") === id) {
        return redirect(`?${new URLSearchParams({ year: String(form.get("year")), rank_by: String(form.get("rank_by")) })}`);
      }
      return { message: intent === "rename" ? "Edition renamed." : "Edition deleted." };
    }
  } else {
    return data({ message: "Invalid edition action." }, { status: 400 });
  }
  const body = await response.json().catch(() => null);
  return data({ message: body?.error ?? "Couldn’t update the Wrapped archive." }, { status: response.status });
}

const galleries = [["songs", "Songs"], ["artists", "Artists"], ["achievements", "Achievements"], ["identity", "Musical Identity"], ["summaries", "Annual summaries"]] as const;
const dateIn = (value: string, zone: string) => new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short", timeZone: zone }).format(new Date(value));

function ArchiveComparison({ editions }: { editions: WrappedEdition[] }) {
  const [left, setLeft] = useState("");
  const [right, setRight] = useState("");
  if (editions.length < 2) return null;
  const first = editions.find(row => row.id === left);
  const second = editions.find(row => row.id === right);
  const comparison = first && second && first.id !== second.id ? [first, second] : [];
  return <section className="card p-4 sm:p-6 space-y-3">
    <h2 className="text-xl font-semibold">Compare saved editions</h2>
    <div className="flex flex-wrap gap-3">
      {[{ label: "First edition", value: left, set: setLeft }, { label: "Second edition", value: right, set: setRight }].map(field =>
        <label key={field.label} className="flex flex-col gap-1 min-w-0 max-w-full">{field.label}
          <select className="rounded border p-2 max-w-full" value={field.value} onChange={event => field.set(event.target.value)}>
            <option value="">Choose edition</option>
            {editions.map(edition => <option key={edition.id} value={edition.id}>{edition.year} · {edition.name} · {dateIn(edition.generated_at, edition.timezone)}</option>)}
          </select>
        </label>)}
    </div>
    {comparison.length > 0 && <div className="grid gap-3 sm:grid-cols-2">
      {comparison.map(edition => <div key={edition.id} className="rounded border border-(--color-bg-tertiary) p-3 min-w-0">
        <h3 className="font-semibold break-words">{edition.name}</h3>
        <p className="text-sm">{edition.year} · {edition.calendar_year_complete ? "Completed year" : "Partial year"}</p>
        <p>{edition.totals.plays.toLocaleString()} plays · {durationLabel(edition.totals.estimated_seconds)} estimated</p>
        <p>{edition.totals.unique_tracks.toLocaleString()} songs · {edition.totals.unique_artists.toLocaleString()} artists</p>
        <p className="text-sm">Cutoff {dateIn(edition.cutoff_exclusive, edition.timezone)} · {edition.timezone}</p>
        <Link to={`?edition=${edition.id}`} className="wrapped-action mt-2">Open in Studio</Link>
      </div>)}
      <p className="sm:col-span-2 text-sm text-(--color-fg-secondary)">Each column uses its saved cutoff, source scope and calculation versions.</p>
    </div>}
  </section>;
}

function ArchiveManager({ report, saved, editions, archiveAvailable, signInRequired }: ReturnType<typeof useLoaderData<typeof clientLoader>>) {
  const fetcher = useFetcher<typeof clientAction>();
  const [deleteID, setDeleteID] = useState<string>();
  const busy = fetcher.state !== "idle";
  const hiddenFields = <>
    <input type="hidden" name="year" value={report.period.year} />
    <input type="hidden" name="rank_by" value={report.rank_by} />
  </>;
  return <>
    <section className="card p-4 sm:p-6 space-y-3">
      <h2 className="text-xl font-semibold">Saved editions</h2>
      {archiveAvailable ? <>
        <fetcher.Form method="post" className="flex flex-wrap items-end gap-2">
          {hiddenFields}
          <label className="flex flex-col gap-1 max-w-full">New edition name
            <input className="rounded border bg-(--color-bg) p-2" name="name" required maxLength={100}
              defaultValue={`${report.period.year} Wrapped`} key={report.period.year} />
          </label>
          <button name="intent" value="create" type="submit" disabled={busy} className="wrapped-action">
            {saved ? "Regenerate as a new edition" : "Save a new edition"}
          </button>
        </fetcher.Form>
        <p className="text-sm text-(--color-fg-secondary)">Saving calculates a new snapshot from the current listening history.</p>
        <p role="status" className="text-sm" aria-live="polite">{busy ? "Updating archive…" : fetcher.data?.message}</p>
        {editions.length === 0 ? <p>No editions saved yet.</p> :
          <ul className="divide-y divide-(--color-bg-tertiary)">
            {editions.map(edition => <li key={edition.id} className="py-3 space-y-2">
              <Link to={`?edition=${edition.id}`} className="font-semibold hover:underline break-words">{edition.name}</Link>
              <p className="text-sm">{edition.year} · {edition.calendar_year_complete ? "Completed year" : "Partial year"} · Saved {dateIn(edition.generated_at, edition.timezone)}</p>
              <div className="flex flex-wrap gap-2">
                <Link to={`/wrapped?edition=${edition.id}`} className="wrapped-action">Play edition</Link>
                <details>
                  <summary className="wrapped-action">Rename</summary>
                  <fetcher.Form method="post" className="flex flex-wrap items-end gap-2 mt-2">
                    <input type="hidden" name="id" value={edition.id} />
                    <label className="flex flex-col gap-1 max-w-full">Edition name
                      <input className="rounded border bg-(--color-bg) p-2" name="name" defaultValue={edition.name} required maxLength={100} key={edition.name} />
                    </label>
                    <button type="submit" name="intent" value="rename" className="wrapped-action" disabled={busy}>Save name</button>
                  </fetcher.Form>
                </details>
                <button type="button" onClick={() => setDeleteID(edition.id)} className="wrapped-action" disabled={busy}>Delete</button>
              </div>
              {deleteID === edition.id && <fetcher.Form method="post" className="flex flex-wrap items-center gap-2 p-2 rounded border" aria-label="Confirm edition deletion">
                {hiddenFields}
                <input name="id" type="hidden" value={edition.id} />
                <span>Delete this saved edition permanently?</span>
                <button type="submit" name="intent" value="delete" disabled={busy} className="wrapped-action">Delete edition</button>
                <button type="button" onClick={() => setDeleteID(undefined)} className="wrapped-action">Cancel</button>
              </fetcher.Form>}
            </li>)}
          </ul>}
      </> : <p>{signInRequired ? "Sign in to save or open private editions." : "The saved editions list is currently unavailable."}</p>}
    </section>
    <ArchiveComparison editions={editions} />
  </>;
}

function StudioGallery({ report, saved }: { report: WrappedYear; saved?: WrappedEditionDetail }) {
  const stories = useMemo(() => wrappedSongStories(report), [report]);
  const chapters = useMemo(() => createWrappedChapters(report, stories), [report, stories]);
  const gallery = useMemo(() => wrappedStudioGallery(report, chapters, stories), [report, chapters, stories]);
  const [tab, setTab] = useState<keyof typeof gallery>("songs");
  const [selected, setSelected] = useState("");
  const items = gallery[tab];
  const scene = items.find(item => item.name === selected) ?? items[0];
  return <>
    <section className="card p-4 sm:p-6 space-y-3">
      <h2 className="text-xl font-semibold">Stories and chapters</h2>
      <ul className="flex flex-wrap gap-2">
        {chapters.map(chapter => <li key={chapter.name}><Link className="wrapped-action"
          to={`/wrapped${wrappedViewQuery(report, saved?.edition, chapter.theme)}`}>{chapter.name}</Link></li>)}
      </ul>
    </section>
    <section className="card p-4 sm:p-6 space-y-4">
      <h2 className="text-xl font-semibold">Collectibles and exports</h2>
      <div role="group" aria-label="Wrapped galleries" className="flex flex-wrap gap-2">
        {galleries.map(([key, label]) => <button className="wrapped-action" type="button" key={key} aria-pressed={tab === key}
          onClick={() => { setTab(key); setSelected(""); }}>{label}</button>)}
      </div>
      {items.length === 0 ? <p>No cards available for this recap.</p> :
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,11rem),1fr))] gap-2">
          {items.map((item, i) => <button type="button" aria-pressed={item === scene} className="wrapped-action min-w-0 text-left"
            key={item.name} onClick={() => setSelected(item.name)}>
            {item.artwork ? <img className="w-10 h-10 shrink-0 rounded object-cover" src={item.artwork} alt="" loading="lazy" /> : <Disc3 aria-hidden="true" size={22} />}
            <span className="min-w-0 break-words">{item.title}<span className="block text-xs">{item.lead || `Card ${i + 1}`}</span></span>
          </button>)}
        </div>}
      {scene && <div aria-live="polite" className="border-t border-(--color-bg-tertiary) pt-3">
        <p className="font-semibold">{scene.title}</p>
        <ul className="text-sm">{scene.lines.map((line, i) => <li key={i}>{line.label} · {line.value}</li>)}</ul>
      </div>}
      <WrappedExports report={report} chapters={chapters} current={chapters[0]} stories={stories} selection={{}} preview={scene} />
      <div className="flex flex-wrap gap-2">
        <button type="button" className="wrapped-action" onClick={() => downloadWrappedJSON(report, wrappedJSONName(report, saved?.edition))}>Download annual JSON</button>
        {saved && <button type="button" className="wrapped-action" onClick={() => downloadWrappedJSON(saved, `koito-wrapped-archive-${saved.edition.id}.json`)}>Download edition JSON</button>}
      </div>
    </section>
  </>;
}

export default function WrappedStudio() {
  const view = useLoaderData<typeof clientLoader>();
  const { report, saved } = view;
  const { period } = report;
  const currentYear = Number(new Intl.DateTimeFormat("en", { year: "numeric", timeZone: period.timezone }).format(new Date()));
  const sources = saved?.snapshot.sources;
  return <main className="wrapped-page space-y-5">
    <header className="wrapped-header">
      <div>
        <h1 className="wrapped-brand">Wrapped Studio</h1>
        <p className="wrapped-caption">{saved ? `Saved edition · ${saved.edition.name}`
          : period.calendar_year_complete ? "Live recap" : "Live preview"} · {period.year} · {period.timezone}
          {report.dataset === "synthetic" && " · Synthetic history"}</p>
      </div>
      <Form method="get" className="wrapped-controls" key={`${period.year}:${report.rank_by}`}>
        <label>Year <input name="year" type="number" min={1} max={currentYear} required defaultValue={period.year} /></label>
        <label>Rank by <select name="rank_by" defaultValue={report.rank_by}><option value="plays">Plays</option><option value="time">Listening time</option></select></label>
        <button type="submit" className="wrapped-action">Load live recap</button>
      </Form>
      <Link className="wrapped-action" to={`/wrapped${wrappedViewQuery(report, saved?.edition)}`}>Open presentation</Link>
      <Link className="wrapped-action" to={`/wrapped/playground${wrappedViewQuery(report, saved?.edition)}`}>Presentation playground</Link>
    </header>
    {report.dataset === "synthetic" && <p className="text-sm text-(--color-fg-secondary)">Demo editions are temporary and use fictional history.</p>}
    {saved && <section className="card p-4 space-y-2">
      <h2 className="font-semibold">Edition details</h2>
      <p>Generated {dateIn(saved.edition.generated_at, saved.edition.timezone)} · {saved.edition.application_version} · Archive v{saved.edition.archive_version}</p>
      <p>Listening cutoff {dateIn(saved.edition.cutoff_exclusive, saved.edition.timezone)} (exclusive) · {saved.edition.calendar_year_complete ? "Completed year" : "Partial year"}</p>
      <p className="text-sm">{!sources || sources.scope === "legacy_instance_all_recorded"
        ? "All recorded history at generation." : `Saved scope: ${sources.scope}.`} Statistics are saved. Artwork and presentation can change.</p>
      <details className="text-sm">
        <summary>Saved methodology and source breakdown</summary>
        <p className="mt-2">Raw client labels are recorded evidence. Unknown labels may include older listening history.</p>
        {sources?.breakdown.length ? <ul className="mt-2 space-y-1">{sources.breakdown.map(row =>
          <li key={row.client} className="break-words">{row.client || "Unlabeled"} · {row.plays.toLocaleString()} plays · {durationLabel(row.estimated_seconds)} estimated</li>)}</ul> : null}
        <ul className="mt-2 flex flex-wrap gap-x-4 gap-y-1">{Object.entries(saved.snapshot.methodologies).map(([name, version]) =>
          <li key={name}>{name.replaceAll("_", " ")} v{version}</li>)}</ul>
      </details>
    </section>}
    <ArchiveManager {...view} />
    <StudioGallery key={saved?.edition.id ?? `${period.year}:${report.rank_by}`} report={report} saved={saved} />
  </main>;
}
