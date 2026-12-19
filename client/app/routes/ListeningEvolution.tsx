import { useQuery } from "@tanstack/react-query";
import { fetchAnalytics, type AnalyticsSource } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";
import type { DailyLoop, DailyLoopPage, RepeatSession, RepeatSessionPage } from "api/repeatSessions";
import { useEffect, useId, useState, type ReactNode } from "react";
import { CalendarDays, ChevronRight, Headphones, ListFilter, Music2, Repeat2, Search, Trophy, type LucideIcon } from "lucide-react";
import { Form, Link, useSearchParams } from "react-router";
import HourlyListeningChart, { hourLabel } from "~/components/HourlyListeningChart";
import Image from "~/components/primitives/Image";
import { repeatSessionDateBounds } from "~/utils/chartCalendar";

function durationLabel(seconds: number, exact = false) {
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor(seconds / 60) % 60;
  const remainder = seconds % 60;
  return [
    hours ? `${hours.toLocaleString()}h` : "",
    minutes ? `${minutes}m` : "",
    !hours && !minutes || exact && remainder ? `${remainder}s` : "",
  ].filter(Boolean).join(" ");
}

function ListenDate({ value, compact = false }: { value: string; compact?: boolean }) {
  const date = new Date(value);
  return <time dateTime={value}>{compact ? date.toLocaleDateString(undefined, {
    year: "numeric", month: "short", day: "numeric",
  }) : date.toLocaleString()}</time>;
}

const muted = "text-(--color-fg-secondary)";
const accentText = "text-[color:color-mix(in_srgb,var(--color-primary)_56%,var(--color-fg))]";
const control = "rounded-lg border border-(--color-bg-tertiary) bg-(--color-bg) text-sm";
const trigger = `${control} flex min-h-10 cursor-pointer list-none items-center gap-2 px-3 [&::-webkit-details-marker]:hidden`;
const sortLabels = { plays: "Plays", date: "Date", time: "Listening time" };

function ListeningFilters({ params, daily = false, personal = false }: { params: URLSearchParams; daily?: boolean; personal?: boolean }) {
  const [dateError, setDateError] = useState("");
  const hasDates = !!(params.get("from") || params.get("to"));
  const sort = params.get("sort") || "plays";
  const sortLabel = sortLabels[sort as keyof typeof sortLabels] ?? sortLabels.plays;
  return (
    <Form method="get" className="mt-4" onSubmit={event => {
      const fields = new FormData(event.currentTarget);
      try {
        const from = String(fields.get("from"));
        const to = String(fields.get("to"));
        if (daily || personal) {
          if (from && to && from > to) throw new RangeError();
        } else {
          repeatSessionDateBounds(from, to);
        }
        setDateError("");
      } catch {
        event.preventDefault();
        setDateError("Choose a valid date range. The end date must be on or after the start date.");
      }
    }}>
      {daily && <input type="hidden" name="view" value="daily-loops" />}
      <div className="flex flex-wrap items-start gap-2">
        <label className={`${control} flex min-h-10 min-w-0 basis-full items-center gap-2 px-3 sm:basis-52 sm:flex-1`}>
          <Search size={16} aria-hidden="true" className={`shrink-0 ${muted}`} />
          <span className="sr-only">Search track or artist</span>
          <input type="search" name="q" maxLength={200} placeholder="Search music" defaultValue={params.get("q") ?? ""}
            className="min-w-0 flex-1 py-2" />
        </label>
        <details name="session-filters" className="relative">
          <summary className={trigger}><CalendarDays size={15} aria-hidden="true" />{hasDates ? "Date range" : "All time"}</summary>
          <div className="card mt-2 grid max-w-full gap-3 p-3 sm:absolute sm:right-0 sm:z-10 sm:w-56 sm:max-w-none">
            <label className="grid gap-1 text-sm">{daily ? "From" : "Started from"}
              <input type="date" name="from" defaultValue={params.get("from") ?? ""} className={`${control} w-full min-w-0 p-2`} />
            </label>
            <label className="grid gap-1 text-sm">Through
              <input type="date" name="to" defaultValue={params.get("to") ?? ""} className={`${control} w-full min-w-0 p-2`} />
            </label>
          </div>
        </details>
        <details name="session-filters" className="relative min-w-0">
          <summary className={trigger}><ListFilter size={15} aria-hidden="true" />{sortLabel}</summary>
          <div className="card mt-2 grid max-w-full gap-3 p-3 sm:absolute sm:right-0 sm:z-10 sm:w-56 sm:max-w-none">
            <label className="grid gap-1 text-sm">Sort by
              <select name="sort" defaultValue={sort} className={`${control} w-full min-w-0 p-2`}>
                <option value="plays">Recorded plays</option>
                <option value="date">{daily ? "Calendar date" : "Start date"}</option>
                {!daily && <option value="time">Estimated listening time</option>}
              </select>
            </label>
            <label className="grid gap-1 text-sm">Order
              <select name="order" defaultValue={params.get("order") || "desc"} className={`${control} w-full min-w-0 p-2`}>
                <option value="desc">Descending</option>
                <option value="asc">Ascending</option>
              </select>
            </label>
          </div>
        </details>
        <button className={`${control} min-h-10 px-3 hover:bg-(--color-bg-secondary)`} type="submit">Apply</button>
        {[...params.keys()].some(key => key !== "view") &&
          <Link to={daily ? "?view=daily-loops" : "/listening-evolution"} className={`self-center px-1 text-sm underline ${muted}`}>Reset</Link>}
      </div>
      {dateError && <p role="alert" className="mt-2 text-sm">{dateError}</p>}
    </Form>
  );
}

function ListeningTrack({ track, date, featured = false }: { track: RepeatSession["track"]; date: ReactNode; featured?: boolean }) {
  return (
    <div className="min-w-0 [overflow-wrap:anywhere]">
      <Link to={`/track/${track.id}`} className={`font-semibold hover:underline ${featured ? "text-xl sm:text-2xl" : "text-sm sm:text-base"}`}>
        {track.title}
      </Link>
      {track.artists.length > 0 && <p className={`${muted} mt-0.5 ${featured ? "text-sm sm:text-base" : "text-xs sm:text-sm"}`}>
        {track.artists.map((artist, index) => (
          <span key={artist.id}>{index > 0 && ", "}<Link to={`/artist/${artist.id}`} className="hover:underline">{artist.name}</Link></span>
        ))}
      </p>}
      <p className={`${muted} mt-0.5 ${featured ? "text-sm" : "text-xs"}`}>{date}</p>
    </div>
  );
}

function Overview({ overview }: { overview: RepeatSessionPage["overview"] }) {
  const stats = [
    { icon: Repeat2, label: "Repeat sessions", value: overview.session_count.toLocaleString() },
    { icon: Trophy, label: "Longest run", value: (overview.longest_session?.play_count ?? 0).toLocaleString() },
    { icon: Headphones, label: "Est. listening", value: overview.sessions_with_estimates ? durationLabel(overview.estimated_seconds) : "—" },
  ];
  return (
    <>
      <OverviewCards label="All-time repeat session statistics" stats={stats} />
      {overview.session_count > overview.sessions_with_estimates &&
        <p className={`mt-2 text-xs ${muted}`}>Estimated listening excludes sessions with unknown track duration.</p>}
    </>
  );
}

function OverviewCards({ label, stats }: { label: string; stats: { icon: LucideIcon; label: string; value: string }[] }) {
  return (
    <dl aria-label={label} className="grid grid-cols-3 gap-2 sm:gap-3">
      {stats.map(({ icon: Icon, label, value }) => (
        <div className="card flex min-w-0 flex-col rounded-xl! p-2.5 sm:p-3.5" key={label}>
          <dt className={`order-last mt-0.5 text-xs ${muted}`}>{label}</dt>
          <dd className="text-xl font-semibold tabular-nums [overflow-wrap:anywhere] sm:text-2xl">
            <Icon size={17} className={`mb-1.5 ${accentText}`} aria-hidden="true" />
            {value}
          </dd>
        </div>
      ))}
    </dl>
  );
}

function FeaturedListening({ title, track, date, children }: {
  title: string; track: RepeatSession["track"]; date: ReactNode; children: ReactNode;
}) {
  return (
    <article className="my-4 rounded-2xl border border-(--color-bg-tertiary) bg-[color-mix(in_srgb,var(--color-bg-secondary)_88%,var(--color-primary))] p-4 sm:p-5">
      <h3 className={`flex items-center gap-2 text-xs! font-semibold! uppercase tracking-wider sm:text-sm! ${accentText}`}>
        <Trophy size={16} aria-hidden="true" /> {title}
      </h3>
      <div className="my-4 flex items-center gap-3 sm:gap-4">
        <Image src={track.image.medium} size={100} alt="" className="shrink-0 !rounded-xl max-sm:!size-[74px]" />
        <ListeningTrack track={track} date={date} featured />
      </div>
      {children}
    </article>
  );
}

function FeaturedSession({ session }: { session: RepeatSession }) {
  const bars = Math.min(session.play_count, 58);
  return (
    <FeaturedListening title="All-time longest session" track={session.track} date={<ListenDate value={session.started_at} compact />}>
      <dl className="grid grid-cols-2 gap-3">
        <div className="flex min-w-0 flex-col">
          <dt className={`order-last mt-1 text-xs sm:text-sm ${muted}`}>Consecutive plays</dt>
          <dd className={`text-3xl font-semibold tabular-nums [overflow-wrap:anywhere] sm:text-5xl ${accentText}`}>{session.play_count.toLocaleString()}</dd>
        </div>
        <div className="flex min-w-0 flex-col">
          <dt className={`order-last mt-1 text-xs sm:text-sm ${muted}`}>Estimated listening</dt>
          <dd className={`font-semibold tabular-nums [overflow-wrap:anywhere] ${session.estimated_seconds === null ? "pt-1 text-lg sm:text-2xl" : "text-3xl sm:text-5xl"}`}>
            {session.estimated_seconds === null ? "Unavailable" : durationLabel(session.estimated_seconds)}
          </dd>
        </div>
      </dl>
      <div aria-hidden="true" className="mt-5 flex h-11 items-center gap-0.5 text-(--color-primary) sm:h-14 sm:gap-1">
        {Array.from({ length: bars }, (_, index) => <span key={index} className="w-full min-w-0 rounded-full bg-current"
          style={{ height: `${[92, 72, 55, 76, 59][index % 5]}%`, opacity: 0.48 + (index / bars) * 0.4 }} />)}
      </div>
    </FeaturedListening>
  );
}

function SessionCard({ session, position, longest }: { session: RepeatSession; position: number; longest: number }) {
  const detailsId = useId();
  const [expanded, setExpanded] = useState(false);
  return (
    <li className="card min-w-0 rounded-xl! p-3 sm:p-3.5">
      <div className="grid grid-cols-[auto_auto_minmax(0,1fr)_auto] items-center gap-2 sm:gap-3">
        <span className={`text-xs tabular-nums ${muted}`}>#{position.toLocaleString()}</span>
        <Image src={session.track.image.small} size={46} alt="" lazy className="shrink-0 !rounded-lg max-sm:!size-9" />
        <ListeningTrack track={session.track} date={<ListenDate value={session.started_at} compact />} />
        <button type="button" className="flex min-h-11 cursor-pointer items-center gap-1.5 text-right sm:gap-2"
          aria-label={`${expanded ? "Hide" : "Show"} session details for ${session.track.title}`}
          aria-controls={detailsId} aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
          <span className="grid">
            <strong className={`text-lg font-semibold tabular-nums sm:text-xl ${accentText}`}>{session.play_count.toLocaleString()}</strong>
            <span className={`whitespace-nowrap text-xs ${muted}`}>plays{session.estimated_seconds !== null && ` · ${durationLabel(session.estimated_seconds)}`}</span>
          </span>
          <ChevronRight size={15} aria-hidden="true" className={`${muted} ${expanded ? "rotate-90" : ""}`} />
        </button>
      </div>
      <div aria-hidden="true" className="mt-2.5 h-[3px] overflow-hidden rounded-full bg-(--color-bg-tertiary)">
        <div className="h-full rounded-full bg-(--color-primary) opacity-75" style={{ width: `${session.play_count / longest * 100}%` }} />
      </div>
      <div id={detailsId} hidden={!expanded}>
        <dl className="mt-3 grid grid-cols-2 gap-3 border-t border-(--color-bg-tertiary) pt-3 text-xs sm:grid-cols-4 sm:text-sm">
          <div><dt className={muted}>First recorded play</dt><dd><ListenDate value={session.started_at} /></dd></div>
          <div><dt className={muted}>Last recorded play</dt><dd><ListenDate value={session.ended_at} /></dd></div>
          <div><dt className={muted}>Estimated listening</dt><dd>{session.estimated_seconds === null ? "Unavailable" : durationLabel(session.estimated_seconds, true)}</dd></div>
          <div><dt className={muted}>Elapsed span</dt><dd>{durationLabel(session.elapsed_seconds, true)}</dd></div>
        </dl>
      </div>
    </li>
  );
}

function EvolutionPagination({ data }: { data: DailyLoopPage | RepeatSessionPage }) {
  const [params] = useSearchParams();
  const pages = Math.max(1, Math.ceil(data.total_record_count / data.items_per_page));
  const pageLink = (page: number) => {
    const next = new URLSearchParams(params);
    next.set("page", String(page));
    return `?${next}`;
  };
  if (pages <= 1) return null;
  return (
    <nav aria-label="Result pages" className="mt-5 flex flex-wrap items-center justify-center gap-4 text-sm">
      {data.current_page > 1 && <Link className="underline" to={pageLink(data.current_page - 1)}>Previous page</Link>}
      <span>Page {data.current_page} of {pages}</span>
      {data.has_next_page && <Link className="underline" to={pageLink(data.current_page + 1)}>Next page</Link>}
    </nav>
  );
}

function CalendarDate({ date }: { date: string }) {
  return (
    <time dateTime={date}>{new Date(`${date}T00:00:00Z`).toLocaleDateString(undefined, {
      year: "numeric", month: "short", day: "numeric", timeZone: "UTC",
    })}</time>
  );
}

function DailyPlayTime({ value, timezone }: { value: string; timezone: string }) {
  let label = value.slice(11, 19);
  try {
    label = new Date(value).toLocaleTimeString(undefined, { timeZone: timezone, timeZoneName: "short" });
  } catch {
    // The server may report the special Go timezone name "Local".
  }
  return <time dateTime={value}>{label}</time>;
}

function DailyLoopCard({ loop, timezone, recordCount }: { loop: DailyLoop; timezone: string; recordCount: number }) {
  const detailsId = useId();
  const [expanded, setExpanded] = useState(false);
  const peak = Math.max(...loop.hours);
  const peakHour = loop.hours.indexOf(peak);
  return (
    <li className="card min-w-0 rounded-xl! p-3 sm:p-3.5">
      <div className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-3">
        <Image src={loop.track.image.small} size={46} alt="" lazy className="!rounded-lg max-sm:!size-9" />
        <ListeningTrack track={loop.track} date={<CalendarDate date={loop.date} />} />
        <button type="button" className="flex min-h-11 cursor-pointer items-center gap-1.5 text-right sm:gap-2"
          aria-label={`${expanded ? "Hide" : "Show"} daily loop details for ${loop.track.title}`}
          aria-controls={detailsId} aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
          <span className={`grid text-xs ${muted}`}>
            <strong className={`text-lg font-semibold tabular-nums sm:text-xl ${accentText}`}>{loop.play_count.toLocaleString()}</strong>
            plays
          </span>
          <ChevronRight size={15} aria-hidden="true" className={`${muted} ${expanded ? "rotate-90" : ""}`} />
        </button>
      </div>
      <div aria-hidden="true" className="mt-2.5 h-[3px] overflow-hidden rounded-full bg-(--color-bg-tertiary)">
        <div className="h-full rounded-full bg-(--color-primary) opacity-75" style={{ width: `${loop.play_count / recordCount * 100}%` }} />
      </div>
      <div id={detailsId} hidden={!expanded}>
        {expanded && <>
          <dl className="mt-3 grid grid-cols-2 gap-3 border-t border-(--color-bg-tertiary) pt-3 text-xs sm:grid-cols-3 sm:text-sm">
            <div><dt className={muted}>First play</dt><dd><DailyPlayTime value={loop.first_play} timezone={timezone} /></dd></div>
            <div><dt className={muted}>Last play</dt><dd><DailyPlayTime value={loop.last_play} timezone={timezone} /></dd></div>
            <div><dt className={muted}>Peak listening hour</dt><dd>{hourLabel(peakHour)} · {peak.toLocaleString()} {peak === 1 ? "play" : "plays"}</dd></div>
          </dl>
          <figure className="mt-4">
            <figcaption className={`text-sm ${muted}`}>Recorded plays by local hour</figcaption>
            <HourlyListeningChart hours={loop.hours.map((value, hour) => ({ hour, value }))} unit="plays" />
          </figure>
        </>}
      </div>
    </li>
  );
}

function DailyLoops({ data }: { data: DailyLoopPage }) {
  const [params] = useSearchParams();
  const { overview } = data;
  const record = overview.record;
  return (
    <section aria-label="Daily Loops">
      <OverviewCards label="All-time daily loop statistics" stats={[
        { icon: Repeat2, label: "Total daily loops", value: overview.total_loops.toLocaleString() },
        { icon: Trophy, label: "Highest daily play count", value: record?.play_count.toLocaleString() ?? "—" },
        { icon: Music2, label: "Unique qualifying songs", value: overview.unique_songs.toLocaleString() },
      ]} />
      {record && (
        <FeaturedListening title="All-time daily loop record" track={record.track} date={<CalendarDate date={record.date} />}>
          <p className={`text-3xl font-semibold tabular-nums sm:text-5xl ${accentText}`}>{record.play_count.toLocaleString()}</p>
          <p className={`mt-1 text-sm ${muted}`}>Recorded plays in one day</p>
        </FeaturedListening>
      )}
      <section aria-labelledby="daily-loop-history" className="mt-5">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h3 id="daily-loop-history" className="text-lg! font-semibold! normal-case!">Daily loop history</h3>
          <p role="status" className={`text-sm ${muted}`}>
            {data.total_record_count.toLocaleString()} {data.total_record_count === 1 ? "daily loop" : "daily loops"}
          </p>
        </div>
        <p className={`mt-1 text-sm ${muted}`}>At least {data.minimum_plays} plays of one song in one day · {data.timezone}</p>
        <ListeningFilters key={params.toString()} params={params} daily />
        {data.items.length ? (
          <ul className="mt-4 grid gap-2.5">
            {data.items.map((loop, index) => <DailyLoopCard key={`${loop.track.id}-${loop.first_play}-${index}`}
              loop={loop} timezone={data.timezone} recordCount={record?.play_count ?? loop.play_count} />)}
          </ul>
        ) : <p className="card mt-4 rounded-xl p-5">{record ? "No daily loops match these filters." : `No song has reached ${data.minimum_plays} plays in a day yet.`}</p>}
        <EvolutionPagination data={data} />
      </section>
    </section>
  );
}

export default function ListeningEvolution() {
  const { analytics } = useAppContext();
  const [search, setSearch] = useSearchParams();
  const [previousScope, setPreviousScope] = useState<string>();
  const scopeKey = `${analytics.key ?? ""}:${analytics.current.id}`;
  const changing = previousScope !== undefined && previousScope !== scopeKey;
  const personal = analytics.current.id !== "legacy";
  const view = search.get("view") === "daily-loops" ? "daily-loops" : "repeat-sessions";

  useEffect(() => {
    if (!analytics.ready) return;
    if (changing && search.has("page")) {
      const next = new URLSearchParams(search);
      next.delete("page");
      setSearch(next, { replace: true });
    }
    setPreviousScope(scopeKey);
  }, [analytics.ready, changing, search, scopeKey, setSearch]);

  const params = new URLSearchParams();
  for (const field of ["from", "to", "sort", "order", "q", "page"]) {
    const value = search.get(field);
    if (value) params.set(field, value);
  }
  const encoded = params.toString();
  const query = useQuery({
    queryKey: ["analytics", "evolution", scopeKey, view, encoded],
    enabled: analytics.ready && !changing,
    queryFn: async ({ signal }): Promise<{ view: "daily-loops"; data: DailyLoopPage } | { view: "repeat-sessions"; data: RepeatSessionPage }> => {
      const params = new URLSearchParams(encoded);
      if (personal || view === "daily-loops") params.set("tz", Intl.DateTimeFormat().resolvedOptions().timeZone);
      if (view === "repeat-sessions" && !personal) {
        const dates = repeatSessionDateBounds(params.get("from") ?? "", params.get("to") ?? "");
        if (dates.start !== undefined) params.set("from", String(dates.start));
        if (dates.end !== undefined) params.set("to", String(dates.end));
      }
      if (personal) {
        if (view === "daily-loops") return { view, data: await fetchAnalytics<DailyLoopPage & { sources: AnalyticsSource[] }>(view, analytics.current, params, signal) };
        return { view, data: await fetchAnalytics<RepeatSessionPage & { sources: AnalyticsSource[] }>(view, analytics.current, params, signal) };
      }
      const response = await fetch(`/apis/web/v1/${view}?${params}`, { signal });
      if (!response.ok) throw new Error("Could not load listening history.");
      if (view === "daily-loops") return { view, data: await response.json() as DailyLoopPage };
      return { view, data: await response.json() as RepeatSessionPage };
    },
  });
  const result = query.data;
  return (
    <main className="mx-auto my-4 w-[calc(100%-1rem)] max-w-[960px] min-w-0 rounded-2xl border border-(--color-bg-tertiary) p-3 sm:my-8 sm:w-11/12 sm:p-5">
      <h1 className="text-2xl! leading-tight! font-semibold! sm:text-3xl!">Listening Evolution</h1>
      <p className={`mt-1 text-sm ${muted}`}>Discover the patterns behind your music history.</p>
      <nav aria-label="Listening Evolution views" className="my-4 flex flex-wrap gap-4">
        {[["repeat-sessions", "Repeat Sessions", "/listening-evolution"], ["daily-loops", "Daily Loops", "?view=daily-loops"]].map(([tab, label, to]) => (
          <Link key={tab} to={to} aria-current={view === tab ? "page" : undefined}
            className={`border-b-2 pb-2 font-semibold ${view === tab ? "border-(--color-primary)" : `border-transparent ${muted}`}`}>{label}</Link>
        ))}
      </nav>
      {personal && <p className={`mb-4 text-sm ${muted}`}>
        {analytics.current.label} · {view === "repeat-sessions" ? "Runs are detected within the selected listening history. Repeat time uses catalog estimates." : "Day totals use plays from the selected sources."}
      </p>}
      {changing || query.isPending ? <p role="status">Loading listening patterns…</p>
        : query.isError ? <p role="alert">{query.error.message}</p>
        : result?.view === "daily-loops" ? <DailyLoops key={scopeKey} data={result.data} />
        : result && <RepeatSessions key={scopeKey} data={result.data} personal={personal} />}
    </main>
  );
}

function RepeatSessions({ data, personal }: { data: RepeatSessionPage; personal: boolean }) {
  const [params] = useSearchParams();
  const longest = data.overview.longest_session;
  return (
      <section aria-label="Repeat Sessions">
        <Overview overview={data.overview} />
        {longest && <FeaturedSession session={longest} />}
        <section aria-labelledby="session-history" className="mt-5">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <h3 id="session-history" className="text-lg! font-semibold! normal-case!">Session history</h3>
            <p role="status" className={`text-sm ${muted}`}>
              {data.total_record_count.toLocaleString()} {data.total_record_count === 1 ? "session" : "sessions"}
            </p>
          </div>
          <ListeningFilters key={params.toString()} params={params} personal={personal} />
          {data.items.length ? (
            <ul className="mt-4 grid gap-2.5">
              {data.items.map((session, index) => <SessionCard key={`${session.track.id}-${session.started_at}-${index}`} session={session}
                position={(data.current_page - 1) * data.items_per_page + index + 1} longest={longest?.play_count ?? session.play_count} />)}
            </ul>
          ) : <p className="card mt-4 rounded-xl p-5">No repeat sessions match these filters.</p>}
          <EvolutionPagination data={data} />
        </section>
        <p className={`mt-5 text-xs ${muted}`}>
          Repeat sessions contain {data.minimum_plays} or more consecutive recorded plays. Listening time uses stored track duration. Elapsed span is the time between the first and last recorded plays.
        </p>
      </section>
  );
}
