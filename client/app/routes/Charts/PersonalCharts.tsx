import { useQuery } from "@tanstack/react-query";
import { useAppContext } from "~/providers/AppProvider";
import { durationLabels } from "api/analytics";
import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { Activity, AudioLines, Medal, MoveDown, MoveUp } from "lucide-react";
import { chartQuery, fetchPersonalCharts, type ChartFilters, type ChartRecord, type ChartReport } from "api/personalCharts";
import { ChartIdentity, ChartMovement, ChartPagination, ChartSelectors, chartRowTime } from "~/components/charts/ChartParts";
import { PersonalChartRace } from "~/components/charts/PersonalChartRace";
import { chartPeriodLabel, chartStart, formatChartCutoff, stepPersonalChart } from "~/utils/personalChartDates";

const views = [["standings", "Standings"], ["records", "Records"], ["leaders", "Number Ones"], ["race", "Race"]] as const;
const limit = 25;

const kindLabels = { songs: "Songs", artists: "Artists", albums: "Albums" };
const periodNames = { weekly: "week", monthly: "month", yearly: "year" };
const recordLabels: Record<string, string> = {
  number_ones: "Most periods at No. 1", reign: "Longest No. 1 reign", periods: "Most periods on chart",
  run: "Longest chart run", reentries: "Most re-entries", climb: "Biggest climb", fall: "Biggest fall", debut: "Highest debut",
};

export default function PersonalCharts() {
  const { analytics } = useAppContext();
  const [query, changeQuery] = useSearchParams();
  const filters: ChartFilters = {
    kind: (query.get("kind") || "songs") as ChartFilters["kind"],
    period: (query.get("period") || "weekly") as ChartFilters["period"],
    rank_by: (query.get("rank_by") || "plays") as ChartFilters["rank_by"],
  };
  const view = query.get("view") ?? "standings";
  const mode = filters.rank_by === "time" && analytics.current.id !== "legacy" ? analytics.duration : "estimated";
  const scopeKey = `${analytics.key ?? ""}:${analytics.current.id}:${mode}`;
  const [previousScope, setPreviousScope] = useState<string>();
  const changing = previousScope !== undefined && previousScope !== scopeKey;
  useEffect(() => {
    if (!analytics.ready) return;
    if (changing && query.has("page")) {
      const next = new URLSearchParams(query);
      next.delete("page");
      changeQuery(next, { replace: true });
    }
    setPreviousScope(scopeKey);
  }, [analytics.ready, changing, changeQuery, query, scopeKey]);
  const result = useQuery({
    queryKey: ["analytics", "personal-charts", scopeKey, query.toString()],
    enabled: analytics.ready && !changing,
    queryFn: ({ signal }) => {
      const params = new URLSearchParams(query);
      params.set("limit", String(limit));
      return fetchPersonalCharts(params, signal, analytics.current, mode);
    },
    retry: false,
  });
  if (!result.data || result.isError || changing) return <main className="personal-charts">
    <h1>Personal Music Charts</h1>
    {result.isError ? <p role="alert">{result.error.message} <button onClick={() => void result.refetch()}>Retry</button></p>
      : <p role="status">Loading chart…</p>}
  </main>;
  const report = result.data;
  const frame = report.frames[0];
  const selected = query.get("at") || report.current;
  const heading = `Top 100 ${kindLabels[filters.kind]}`;
  const set = (updates: Record<string, string | undefined>) => {
    const next = new URLSearchParams(query);
    for (const [key, value] of Object.entries(updates)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    changeQuery(next);
  };
  const previous = stepPersonalChart(selected, filters.period, -1);
  const next = stepPersonalChart(selected, filters.period, 1);
  const periodLabel = (date: string) => chartPeriodLabel(date, filters.period);
  const pick = (value: string) => {
    const key = chartStart(value, filters.period);
    if (key) set({ at: key, page: undefined });
  };

  return <main className="personal-charts">
    <header className="personal-charts-header">
      <span className="personal-chart-kicker"><AudioLines size={18} aria-hidden="true" /> Personal Music Charts</span>
      <h1>{heading}</h1>
      <p>{analytics.current.label} · {filters.rank_by === "plays" ? "Recorded plays" : `${durationLabels[mode]} listening time`}</p>
    </header>
    <ChartSelectors value={filters} onChange={nextFilters => set({
      ...nextFilters, at: query.get("at") ? chartStart(selected, nextFilters.period) : undefined,
      from: undefined, to: undefined, page: undefined, movement: undefined,
    })} />
    <nav className="personal-charts-tabs" aria-label="Chart views">{views.map(([id, name]) => {
      const params = chartQuery(filters, id === "standings" ? selected : undefined);
      params.set("view", id);
      return <Link aria-current={view === id ? "page" : undefined} key={id} to={`?${params}`}>{name}</Link>;
    })}</nav>
    <p className="personal-chart-note">{report.timezone} {report.first ? `· Earliest recorded chart ${periodNames[filters.period]}: ${periodLabel(report.first)}` : "· No recorded history yet"}</p>

    {view === "standings" && frame && <>
      <div className="personal-chart-controls personal-chart-period">
        <button disabled={!report.first || previous < report.first} onClick={() => pick(previous)}>Previous period</button>
        <label>Chart date<input type="date" min={report.first} max={report.current} value={selected} onChange={e => pick(e.target.value)} /></label>
        <button disabled={selected >= report.current} onClick={() => pick(next)}>Next period</button>
        <button disabled={selected === report.current} onClick={() => set({ at: undefined, page: undefined })}>Current period</button>
      </div>
      <h2>{periodLabel(frame.start)} {frame.provisional && <span className="chart-status">Live · provisional</span>}</h2>
      {frame.provisional && <p className="personal-chart-note">Through {formatChartCutoff(report.as_of, report.timezone)}. Movement compares provisional standings with the previous completed period. Peaks and periods on chart count completed periods only.</p>}
      <ChartHighlights report={report} filters={filters} />
      <div className="personal-chart-controls">
        <label>Movement<select value={query.get("movement") ?? ""} onChange={e => set({ movement: e.target.value, page: undefined })}>
          <option value="">All standings</option><option value="up">Climbs</option><option value="down">Falls</option>
          <option value="same">Unchanged</option><option value="new">New entries</option>
          <option value="reentry">Re-entries</option><option value="exit">Chart exits</option>
        </select></label>
      </div>
      <ol className="personal-chart-rows" aria-label="Chart standings">{frame.rows.map(row => <li key={row.id}>
        <div className="personal-chart-rank"><b>{row.rank ? `#${row.rank}` : "—"}</b><ChartMovement row={row} /></div>
        <ChartIdentity id={row.id} kind={filters.kind} entry={report.catalog[row.id]} />
        <div className="personal-chart-numbers"><strong>{row.plays.toLocaleString()} plays</strong><span>{chartRowTime(row)}</span>
          {row.previous && <small>Previous #{row.previous}</small>}
          {row.peak > 0 && <small>Peak #{row.peak} · {row.periods} {filters.period === "weekly" ? "weeks" : filters.period === "monthly" ? "months" : "years"}</small>}
        </div>
      </li>)}</ol>
      {frame.rows.length === 0 && <p className="personal-chart-empty">No chart entries match this period and movement filter.</p>}
      {query.get("movement") === "exit" && frame.rows.length > 0 && <p className="personal-chart-note">Exit values come from the previous chart.</p>}
    </>}

    {(view === "leaders" || view === "race") && <ChartRange key={`${view}:${filters.period}:${query.get("from")}:${query.get("to")}`}
      first={report.first} current={report.current} period={filters.period}
      from={query.get("from") ?? (view === "race" ? frame?.start : undefined)}
      to={query.get("to") ?? report.current}
      label={view === "race" ? "Load race" : "Filter archive"}
      onRange={(from, to) => set({ from, to, page: undefined })} />}

    {view === "leaders" && <section aria-label="Number-one archive">
      <ol className="personal-chart-rows">{[...report.frames].reverse().map(frame => <li key={frame.start}>
        <Link className="personal-chart-date" to={`?${chartQuery(filters, frame.start)}`}>{periodLabel(frame.start)}
          {frame.provisional && <small className="chart-status">Provisional</small>}
        </Link>
        {frame.rows[0] ? <>
          <ChartIdentity id={frame.rows[0].id} kind={filters.kind} entry={report.catalog[frame.rows[0].id]} />
          <div className="personal-chart-numbers"><strong>{frame.rows[0].plays.toLocaleString()} plays</strong>
            <span>{chartRowTime(frame.rows[0])}</span><small>{frame.reign} consecutive at No. 1</small></div>
        </> : <p>No leader</p>}
      </li>)}</ol>
      {!report.total && <p className="personal-chart-empty">No chart periods in this range.</p>}
    </section>}

    {view === "records" && <section aria-label="All-time chart records">
      <p className="personal-chart-note">Completed periods only. Tied leaders share the same record.</p>
      {Object.entries(recordLabels).map(([kind, label]) => {
        const records = report.records?.filter(row => row.kind === kind);
        if (!records?.length) return null;
        return <section className="personal-chart-record" key={kind}><h2>{label}</h2>
          <ol className="personal-chart-rows">{records.map(row => <li key={`${row.id}:${row.period}`}>
            <strong className="personal-record-value">{recordValue(row)}</strong>
            <ChartIdentity id={row.id} kind={filters.kind} entry={report.catalog[row.id]} />
            <Link className="personal-chart-date" to={`?${chartQuery(filters, row.period)}`}>
              {row.from && row.from !== row.period && `${periodLabel(row.from)} – `}{periodLabel(row.period)}
            </Link>
          </li>)}</ol>
        </section>;
      })}
      {!report.total && <p className="personal-chart-empty">No completed chart records yet.</p>}
    </section>}

    {view === "race" && <PersonalChartRace key={scopeKey + query.toString()} report={report} filters={filters} />}
    {view !== "race" && <ChartPagination page={report.page} size={limit} total={report.total} onPage={page => set({ page: String(page) })} />}
  </main>;
}

function recordValue(row: ChartRecord) {
  if (row.previous) return `#${row.previous} → #${row.rank}`;
  if (row.kind === "debut") return `#${row.rank}`;
  return row.value.toLocaleString();
}

function ChartHighlights({ report, filters }: { report: ChartReport; filters: ChartFilters }) {
  const h = report.highlights;
  if (!h?.leader) return null;
  const items = [
    { title: "No. 1", row: h.leader, Icon: Medal },
    { title: "Biggest climb", row: h.climb, Icon: MoveUp },
    { title: "Biggest fall", row: h.fall, Icon: MoveDown },
    { title: "Highest debut", row: h.debut, Icon: Activity },
    { title: "Highest re-entry", row: h.return, Icon: Activity },
  ];
  return <>
    <div className="personal-chart-highlights">
      {items.map(({ title, row, Icon }) => row && <section key={title}><small><Icon size={15} aria-hidden="true" /> {title}</small>
        <ChartIdentity id={row.id} kind={filters.kind} entry={report.catalog[row.id]} />
        <p>#{row.rank} {row.previous ? `· Previously #${row.previous}` : ""}</p>
      </section>)}
    </div>
    <p className="personal-chart-note">{h.new} new · {h.returning} returning · {h.exited} exits</p>
  </>;
}

function ChartRange({ first, current, period, from, to, label, onRange }: {
  first?: string; current: string; period: ChartFilters["period"]; from?: string; to: string;
  label: string; onRange: (from: string, to: string) => void;
}) {
  const [error, setError] = useState("");
  return <form className="personal-chart-controls" onSubmit={event => {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const firstPeriod = chartStart(String(values.get("from") ?? ""), period);
    const lastPeriod = chartStart(String(values.get("to") ?? ""), period);
    if (firstPeriod && lastPeriod && firstPeriod > lastPeriod) {
      setError("Choose a start date on or before the end date.");
      return;
    }
    if (label === "Load race" && firstPeriod && firstPeriod < stepPersonalChart(lastPeriod || current, period, -59)) {
      setError("A race can include up to 60 periods.");
      return;
    }
    setError("");
    onRange(firstPeriod, lastPeriod);
  }}>
    <label>From<input type="date" name="from" min={first && from && from < first ? from : first} max={current} defaultValue={from} /></label>
    <label>Through<input type="date" name="to" min={first} max={current} defaultValue={to} /></label>
    <button>{label}</button>
    {label === "Load race" && <small>Up to 60 periods</small>}
    {error && <p role="alert">{error}</p>}
  </form>;
}
