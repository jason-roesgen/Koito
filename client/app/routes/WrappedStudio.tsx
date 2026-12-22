import { fetchWrappedPremiere, type WrappedPremiere } from "api/wrappedPremiere";
import { WrappedPremiereScreen } from "~/components/wrapped/WrappedPremiere";
import { useEffect, useMemo, useState } from "react";
import { Disc3 } from "lucide-react";
import { data, Form, Link, redirect, useActionData, useFetcher, useLoaderData, useNavigation, useRevalidator, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";
import type { WrappedYear } from "api/wrapped";
import { analyticsChoice, analyticsChoices, durationLabels, durationModes, readDurationMode } from "api/analytics";
import { browserTimezone, downloadWrappedJSON, editionPath, isPersonalEdition, loadWrappedView, wrappedEditionQuery, wrappedJSONName, wrappedViewQuery, type WrappedEdition, type WrappedView } from "api/wrappedArchive";
import { deletePersonalWrapped, discardPersonalWrappedPreview, listPersonalWrapped, stagePersonalWrapped, savePersonalWrapped,
  WrappedArchiveRequestError } from "api/wrappedPersonalArchive";
import { formatListeningDuration } from "~/utils/formatListeningDuration";
import { wrappedDurationCoverage, wrappedDurationLabel, wrappedSourceLabel } from "~/utils/wrappedMetric";
import { WrappedExports } from "~/components/wrapped/Exports";
import { durationLabel } from "~/components/wrapped/Highlights";
import { wrappedStudioGallery } from "~/utils/wrappedExport";
import { wrappedSongStories } from "~/utils/wrappedStories";
import { createWrappedChapters } from "./WrappedPage";

async function studioView(request: Request) {
  const params = new URL(request.url).searchParams;
  if (!["year", "rank_by", "edition", "preview", "archive"].some(key => params.has(key))) return {};
  try {
    return { view: await loadWrappedView(request, true) };
  } catch (error) {
    if (request.signal.aborted) throw error;
    if (error instanceof Response && error.status === 423) {
      const { premiere } = await error.json() as { premiere: WrappedPremiere };
      return { viewLock: premiere };
    }
    const message = error instanceof Response ? await error.text() : "Couldn’t open this Wrapped recap.";
    const recoveryID = error instanceof Response && error.status === 404 ? params.get("preview") : null;
    return { viewError: message, recoveryID };
  }
}

export async function clientLoader({ request }: LoaderFunctionArgs) {
  const legacy = async () => {
    const response = await fetch(editionPath, { signal: request.signal, cache: "no-store" });
    if (!response.ok) throw new WrappedArchiveRequestError("Legacy editions unavailable.", response.status);
    return await response.json() as WrappedEdition[];
  };
  const [view, [legacyList, personal], currentPremiere] = await Promise.all([
    studioView(request),
    Promise.allSettled([legacy(), listPersonalWrapped(request.signal)]),
    fetchWrappedPremiere(request.signal).catch(() => undefined),
  ]);
  const unauthenticated = (result: PromiseSettledResult<WrappedEdition[]>) =>
    result.status === "rejected" && result.reason instanceof WrappedArchiveRequestError && result.reason.status === 401;
  return { ...view, premiere: view.viewLock ?? currentPremiere, editions: [
    ...(personal.status === "fulfilled" ? personal.value : []),
    ...(legacyList.status === "fulfilled" ? legacyList.value : []),
  ], legacyAvailable: legacyList.status === "fulfilled", personalAvailable: personal.status === "fulfilled",
    signInRequired: unauthenticated(legacyList) && unauthenticated(personal) };
}

export async function clientAction({ request }: ActionFunctionArgs) {
  const form = await request.formData();
  const intent = form.get("intent");
  const id = String(form.get("id") ?? "");
  const rank = form.get("rank_by");
  const year = Number(form.get("year"));
  const fail = (message: string, status: number) => data({ message, intent }, { status });
  if (intent === "generate" || intent === "save-personal" || intent === "discard" || intent === "delete-personal") {
    try {
      if (intent === "generate") {
        const choice = analyticsChoice(String(form.get("scope")));
        const mode = readDurationMode(String(form.get("duration_mode")));
        if (!choice || !Number.isInteger(year) || year < 1 || (rank !== "plays" && rank !== "time")) {
          return fail("Choose a reporting year, source scope and ranking metric.", 400);
        }
        if (choice.id === "legacy") return redirect(`?${new URLSearchParams({ year: String(year), rank_by: rank })}`);
        if (!mode) return fail("Choose a listening-time method.", 400);
        const reference = await stagePersonalWrapped({ year, rank_by: rank, sources: [...choice.sources], duration_mode: mode }, browserTimezone(), request.signal);
        // Keep the previous preview until its replacement has been generated successfully.
        if (id) await discardPersonalWrappedPreview(id, request.signal).catch(() => {});
        return redirect(`?${new URLSearchParams({ preview: reference })}`);
      }
      if (intent === "save-personal") {
        const edition = await savePersonalWrapped(id, String(form.get("name") ?? ""), request.signal);
        return redirect(wrappedEditionQuery(edition));
      }
      if (intent === "discard") {
        await discardPersonalWrappedPreview(id, request.signal);
        return redirect("/wrapped/studio");
      }
      await deletePersonalWrapped(id, request.signal);
      const params = new URL(request.url).searchParams;
      if (params.get("edition") === id && params.get("archive") === "2") return redirect("/wrapped/studio");
      return { message: "Edition deleted.", intent };
    } catch (error) {
      if (request.signal.aborted) throw error;
      if (error instanceof WrappedArchiveRequestError) {
        const message = error.status === 404 && intent === "save-personal"
          ? "This preview expired or was discarded. Generate and review a new preview before saving."
          : error.message;
        return fail(message, error.status);
      }
      return fail("Request interrupted. Try again.", 503);
    }
  }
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
const dateIn = (value: string, zone: string) => new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "medium", timeZone: zone }).format(new Date(value));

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
        <p>{editionScope(edition)}</p>
        <p>{edition.totals.plays.toLocaleString()} plays · {isPersonalEdition(edition)
          ? formatListeningDuration(edition.duration.selected_ms)
          : `${durationLabel(edition.totals.estimated_seconds)} estimated`}</p>
        <p>{edition.totals.unique_tracks.toLocaleString()} songs · {edition.totals.unique_artists.toLocaleString()} artists</p>
        <p className="text-sm">Cutoff {dateIn(edition.cutoff_exclusive, edition.timezone)} · {edition.timezone}</p>
        <Link to={wrappedEditionQuery(edition)} className="wrapped-action mt-2">Open in Studio</Link>
      </div>)}
      <p className="sm:col-span-2 text-sm text-(--color-fg-secondary)">Each column uses its saved cutoff, source scope and calculation versions.</p>
    </div>}
  </section>;
}

function ArchiveManager({ view, editions, legacyAvailable, personalAvailable, signInRequired }: Awaited<ReturnType<typeof clientLoader>>) {
  const report = view?.report;
  const saved = view?.saved;
  const fetcher = useFetcher<typeof clientAction>();
  const [deleteID, setDeleteID] = useState<string>();
  const busy = fetcher.state !== "idle";
  const hiddenFields = <>
    <input type="hidden" name="year" value={report?.period.year ?? new Date().getFullYear()} />
    <input type="hidden" name="rank_by" value={report?.rank_by ?? "plays"} />
  </>;
  return <>
    <section className="card p-4 sm:p-6 space-y-3">
      <h2 className="text-xl font-semibold">Saved editions</h2>
      {!signInRequired ? <>
        {legacyAvailable && report && !report.generation && <>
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
        <p className="text-sm text-(--color-fg-secondary)">Legacy save calculates a fresh instance-wide snapshot from the current listening history.</p>
        </>}
        {!personalAvailable && <p>Personal editions are currently unavailable.</p>}
        {!legacyAvailable && <p>Legacy editions are currently unavailable.</p>}
        <p role="status" className="text-sm" aria-live="polite">{busy ? "Updating archive…" : fetcher.data?.message}</p>
        {editions.length === 0 ? (personalAvailable && legacyAvailable ? <p>No editions saved yet.</p> : null) :
          <ul className="divide-y divide-(--color-bg-tertiary)">
            {editions.map(edition => <li key={edition.id} className="py-3 space-y-2">
              <Link to={wrappedEditionQuery(edition)} className="font-semibold hover:underline break-words">{edition.name}</Link>
              <p className="text-sm">{edition.year} · {editionScope(edition)} · {edition.calendar_year_complete ? "Completed year" : "Partial year"} · Cutoff {dateIn(edition.cutoff_exclusive, edition.timezone)} · Saved {dateIn(isPersonalEdition(edition) ? edition.saved_at : edition.generated_at, edition.timezone)}</p>
              <div className="flex flex-wrap gap-2">
                <Link to={`/wrapped${wrappedEditionQuery(edition)}`} className="wrapped-action">Play edition</Link>
                {!isPersonalEdition(edition) && <details>
                  <summary className="wrapped-action">Rename</summary>
                  <fetcher.Form method="post" className="flex flex-wrap items-end gap-2 mt-2">
                    <input type="hidden" name="id" value={edition.id} />
                    <label className="flex flex-col gap-1 max-w-full">Edition name
                      <input className="rounded border bg-(--color-bg) p-2" name="name" defaultValue={edition.name} required maxLength={100} key={edition.name} />
                    </label>
                    <button type="submit" name="intent" value="rename" className="wrapped-action" disabled={busy}>Save name</button>
                  </fetcher.Form>
                </details>}
                <button type="button" onClick={() => setDeleteID(edition.id)} className="wrapped-action" disabled={busy}>Delete</button>
              </div>
              {deleteID === edition.id && <fetcher.Form method="post" className="flex flex-wrap items-center gap-2 p-2 rounded border" aria-label="Confirm edition deletion">
                {hiddenFields}
                <input name="id" type="hidden" value={edition.id} />
                <span>Delete this saved edition permanently?</span>
                <button type="submit" name="intent" value={isPersonalEdition(edition) ? "delete-personal" : "delete"} disabled={busy} className="wrapped-action">Delete edition</button>
                <button type="button" onClick={() => setDeleteID(undefined)} className="wrapped-action">Cancel</button>
              </fetcher.Form>}
            </li>)}
          </ul>}
      </> : <p>{signInRequired ? "Sign in to save or open private editions." : "The saved editions list is currently unavailable."}</p>}
    </section>
    <ArchiveComparison editions={editions} />
  </>;
}

function StudioGallery({ report, saved, preview }: WrappedView) {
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
          to={`/wrapped${wrappedViewQuery(report, saved?.edition, chapter.theme, preview)}`}>{chapter.name}</Link></li>)}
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

function editionScope(edition: WrappedEdition) {
  return isPersonalEdition(edition)
    ? `${wrappedSourceLabel(edition.selected_sources)} · ${durationLabels[edition.duration_mode]}`
    : "Legacy instance-wide · Estimated";
}

function PreviewControls({ view, personalAvailable, premiere }: { view?: WrappedView; personalAvailable: boolean; premiere?: WrappedPremiere }) {
  const navigation = useNavigation();
  const action = useActionData<typeof clientAction>();
  const busy = navigation.state !== "idle";
  const report = view?.report;
  const preview = view?.preview;
  const [year, setYear] = useState(String(report?.period.year ?? premiere?.year ?? new Date().getFullYear()));
  const [rank, setRank] = useState(report?.rank_by ?? "plays");
  const [scope, setScope] = useState(() => report?.generation
    ? report.sources?.join("+") || "personal" : report ? "legacy" : personalAvailable ? "personal" : "legacy");
  const [mode, setMode] = useState(report?.generation?.duration_mode ?? "estimated");
  const yearLocked = !!premiere?.locked && Number(year) >= premiere.year;
  const availableScope = personalAvailable ? scope : "legacy";
  const matches = preview && Number(year) === report?.period.year && rank === report.rank_by &&
    availableScope === (report.sources?.join("+") || "personal") && mode === report.generation?.duration_mode;
  const [expired, setExpired] = useState(false);
  useEffect(() => {
    setExpired(false);
    if (!preview) return;
    const timer = window.setTimeout(() => setExpired(true), Math.max(0, Date.parse(preview.expires_at) - Date.now()));
    return () => window.clearTimeout(timer);
  }, [preview]);

  return <>
    <section className="card space-y-3 p-4 sm:p-6">
      <h2 className="text-xl font-semibold">Recap configuration</h2>
      <Form method="post" className="wrapped-controls">
        <input type="hidden" name="id" value={preview?.reference ?? ""} />
        <label>Year <input name="year" type="number" min={1} max={report?.period.current_year ?? new Date().getFullYear() + 1}
          required value={year} onChange={event => setYear(event.target.value)} /></label>
        <label>Listening history <select name="scope" value={availableScope}
          onChange={event => { setScope(event.target.value); if (event.target.value === "legacy") setMode("estimated"); }}>
          {analyticsChoices.filter(choice => personalAvailable || choice.id === "legacy").map(choice =>
            <option key={choice.id} value={choice.id}>{choice.label}</option>)}
        </select></label>
        <label>Rank by <select name="rank_by" value={rank} onChange={event => setRank(event.target.value === "time" ? "time" : "plays")}>
          <option value="plays">Plays</option><option value="time">Listening time</option>
        </select></label>
        <label>Listening time <select name="duration_mode" value={availableScope === "legacy" ? "estimated" : mode}
          disabled={availableScope === "legacy"} onChange={event => setMode(readDurationMode(event.target.value) ?? "estimated")}>
          {durationModes.map(value => <option value={value} key={value}>{durationLabels[value]}</option>)}
        </select></label>
        <button type="submit" name="intent" value="generate" disabled={busy || yearLocked} className="wrapped-action">
          {availableScope === "legacy" ? "Load legacy recap" : preview ? "Generate new preview" : "Generate preview"}
        </button>
      </Form>
      {yearLocked && <p>Choose an earlier reporting year to generate a recap before the premiere.</p>}
      <p className="wrapped-caption">The reporting interval begins on January 1 in Koito’s effective timezone. A year in progress uses the cutoff at generation.</p>
      {preview && !matches && <p role="status">The configuration has changed. The reviewed preview still uses its original settings.</p>}
      {busy && <p role="status">{navigation.formData?.get("intent") === "generate" ? "Generating recap…" : "Updating Wrapped Studio…"}</p>}
      {!busy && action?.message && <p role="alert">{action.message}</p>}
    </section>
    {preview && <section className="card space-y-3 p-4 sm:p-6">
      <h2 className="text-xl font-semibold">Reviewed preview</h2>
      <p>{report?.period.year} · {wrappedSourceLabel(preview.report.sources)} · {durationLabels[preview.report.duration.mode]} · {preview.report.rank_by === "time" ? "Ranked by listening time" : "Ranked by plays"}</p>
      <p>Cutoff {dateIn(preview.report.generation.cutoff_exclusive, preview.report.period.timezone)} (exclusive) · {preview.report.period.timezone}</p>
      <p>{preview.report.totals.plays ? `${preview.report.totals.plays.toLocaleString()} recorded plays` : "No recorded plays match this history and year."}
        {" · "}{wrappedDurationLabel(preview.report.duration)} {formatListeningDuration(preview.report.duration.selected_ms)}. {wrappedDurationCoverage(preview.report.duration)}</p>
      {expired && <p role="status">The review window ended. Generate a new preview, or retry Save if you already submitted it.</p>}
      <Form method="post" className="flex flex-wrap items-end gap-2" key={preview.reference}>
        <input type="hidden" name="id" value={preview.reference} />
        <label className="flex flex-col gap-1 max-w-full">Edition name
          <input className="rounded border bg-(--color-bg) p-2" name="name" maxLength={100} required
            defaultValue={`${preview.report.period.year} · ${wrappedSourceLabel(preview.report.sources)}`} />
        </label>
        <button name="intent" value="save-personal" type="submit" className="wrapped-action" disabled={busy}>Save reviewed edition</button>
        <button name="intent" value="discard" type="submit" formNoValidate className="wrapped-action" disabled={busy}>Discard preview</button>
      </Form>
      <p className="wrapped-caption">Save preserves the reviewed report. Review expires at {dateIn(preview.expires_at, preview.report.period.timezone)}.</p>
    </section>}
  </>;
}

export default function WrappedStudio() {
  const data = useLoaderData<typeof clientLoader>();
  const { view } = data;
  const revalidator = useRevalidator();
  const report = view?.report;
  const saved = view?.saved;
  const sources = saved?.snapshot.sources;
  return <main className="wrapped-page space-y-5">
    <header className="wrapped-header">
      <div>
        <h1 className="wrapped-brand">Wrapped Studio</h1>
        {view && <p className="wrapped-caption">{saved ? `Saved edition · ${saved.edition.name}`
          : view.preview ? "Reviewed personal preview" : "Legacy live recap"} · {view.report.period.year} · {view.report.period.timezone}
          {view.report.dataset === "synthetic" && " · Synthetic history"}</p>}
      </div>
      {view && <>
        <Link className="wrapped-action" to={`/wrapped${wrappedViewQuery(view.report, saved?.edition, undefined, view.preview)}`}>Open presentation</Link>
        <Link className="wrapped-action" to={`/wrapped/playground${wrappedViewQuery(view.report, saved?.edition, undefined, view.preview)}`}>Presentation playground</Link>
      </>}
    </header>
    {report?.dataset === "synthetic" && <p className="wrapped-caption">Demo editions are temporary and use fictional history.</p>}
    {data.viewError && <p role="alert">{data.viewError} {data.recoveryID && <Link className="underline"
      to={wrappedEditionQuery({ id: data.recoveryID, archive_version: 2 })}>Check for a saved edition</Link>}</p>}
    {!data.signInRequired && (!data.personalAvailable || !data.legacyAvailable) && <button type="button" className="wrapped-action"
      disabled={revalidator.state !== "idle"} onClick={() => void revalidator.revalidate()}>Retry loading archives</button>}
    {data.premiere?.locked && <WrappedPremiereScreen premiere={data.premiere} />}
    <PreviewControls view={view} personalAvailable={!data.signInRequired} premiere={data.premiere} />
    {saved && <section className="card p-4 space-y-2">
      <h2 className="font-semibold">Edition details</h2>
      <p>{editionScope(saved.edition)} · Archive v{saved.edition.archive_version} · {saved.edition.application_version}</p>
      <p>Generated {dateIn(saved.edition.generated_at, saved.edition.timezone)}
        {isPersonalEdition(saved.edition) && ` · Saved ${dateIn(saved.edition.saved_at, saved.edition.timezone)}`}</p>
      <p>Listening cutoff {dateIn(saved.edition.cutoff_exclusive, saved.edition.timezone)} (exclusive) · {saved.edition.calendar_year_complete ? "Completed year" : "Partial year"}</p>
      {isPersonalEdition(saved.edition) && <p>{wrappedDurationCoverage(saved.edition.duration)}</p>}
      <p className="text-sm">Statistics are saved. Artwork, playback availability and presentation can change.</p>
      <details className="text-sm">
        <summary>Saved methodology and source breakdown</summary>
        {sources?.classified_breakdown && <ul className="mt-2 space-y-1">{sources.classified_breakdown.map(row =>
          <li key={row.source}>{wrappedSourceLabel([row.source])} · {row.duration.events.toLocaleString()} plays · {formatListeningDuration(row.duration.selected_ms)}</li>)}</ul>}
        {sources?.breakdown?.length ? <ul className="mt-2 space-y-1">{sources.breakdown.map(row =>
          <li key={row.client} className="break-words">{row.client || "Unlabeled client"} · {row.plays.toLocaleString()} plays · {durationLabel(row.estimated_seconds)} estimated</li>)}</ul> : null}
        <ul className="mt-2 flex flex-wrap gap-x-4 gap-y-1">{Object.entries(saved.snapshot.methodologies).map(([name, version]) =>
          <li key={name}>{name.replaceAll("_", " ")} v{version}</li>)}</ul>
      </details>
    </section>}
    <ArchiveManager {...data} />
    {view && <StudioGallery key={saved?.edition.id ?? view.preview?.reference ?? `${view.report.period.year}:${view.report.rank_by}`} {...view} />}
  </main>;
}
