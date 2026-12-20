import { useQuery } from "@tanstack/react-query";
import { useAppContext } from "~/providers/AppProvider";
import { useState } from "react";
import { Link } from "react-router";
import { Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { chartQuery, fetchPersonalCharts, type ChartFilters, type ChartReport } from "api/personalCharts";
import { chartPeriodLabel } from "~/utils/personalChartDates";
import { ChartMovement, ChartPagination, ChartSelectors, chartRowTime } from "./ChartParts";

export function EntityChartHistory({ kind, id }: { kind: ChartFilters["kind"]; id: number }) {
  const { analytics } = useAppContext();
  const [open, setOpen] = useState(false);
  return <details className="personal-chart-history card" onToggle={e => setOpen(e.currentTarget.open)}>
    <summary>Chart History</summary>
    {open && <History key={`${analytics.key}:${analytics.current.id}:${id}`} kind={kind} id={id} />}
  </details>;
}

function History({ kind, id }: { kind: ChartFilters["kind"]; id: number }) {
  const [filters, setFilters] = useState<ChartFilters>({ kind, period: "weekly", rank_by: "plays" });
  const [page, setPage] = useState(1);
  const { analytics } = useAppContext();
  const { period, rank_by } = filters;
  const mode = rank_by === "time" && analytics.current.id !== "legacy" ? analytics.duration : "estimated";
  const size = 25;
  const result = useQuery({
    queryKey: ["analytics", "personal-chart-career", analytics.key, analytics.current.id, kind, id, period, rank_by, mode, page],
    enabled: analytics.ready,
    queryFn: ({ signal }) => {
      const params = chartQuery({ kind, period, rank_by });
      params.set("view", "history");
      params.set("id", String(id));
      params.set("page", String(page));
      params.set("limit", String(size));
      return fetchPersonalCharts(params, signal, analytics.current, mode);
    },
    retry: false,
  });

  return <div className="personal-chart-history-content">
    <ChartSelectors value={filters} onChange={next => { setFilters(next); setPage(1); }} includeKind={false} />
    <p className="personal-chart-note">{analytics.current.label}</p>
    {result.isError ? <p role="alert">{result.error.message} <button onClick={() => void result.refetch()}>Retry</button></p>
      : result.data ? <ChartCareerDetails report={result.data} filters={filters} size={size} onPage={setPage} />
        : <p role="status">Loading chart history…</p>}
  </div>;
}

function ChartCareerDetails({ report, filters, size, onPage }: {
  report: ChartReport; filters: ChartFilters; size: number; onPage: (page: number) => void;
}) {
  const career = report.career;
  if (!career) return null;
  const fmt = (date: string) => chartPeriodLabel(date, filters.period);
  const point = (p?: {rank: number; period: string}) => p ? `#${p.rank} · ${fmt(p.period)}` : "—";
  const points = report.frames.map(frame => ({
    date: frame.start, rank: frame.rows[0]?.rank ?? null, provisional: frame.provisional,
  }));
  const hasAppearance = points.some(row => row.rank !== null);
  const pagination = <ChartPagination page={report.page} size={size} total={report.total} onPage={onPage} />;
  if (!career.debut && !career.provisional_appearance && !hasAppearance) return <>
    <p>This entry has not appeared in the Top 100 for this chart series.</p>
    {pagination}
  </>;
  const stats = [
    ["Recorded debut", point(career.debut)], ["Peak", point(career.peak)], ["Latest appearance", point(career.latest)],
    ["Periods on chart", career.periods], ["Current run", career.current_run], ["Longest run", career.longest_run],
    ["Periods at No. 1", career.number_ones], ["Current No. 1 reign", career.current_reign], ["Longest No. 1 reign", career.longest_reign],
    ["First No. 1", career.first_number_one ? fmt(career.first_number_one) : "—"], ["Re-entries", career.reentries],
  ];
  return <>
    <p className="personal-chart-note">Career totals reflect completed periods in {report.timezone}. In-progress positions appear separately below.</p>
    <dl className="personal-career-stats">{stats.map(([label, value]) =>
      <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
    {hasAppearance ? <>
      <p className="personal-chart-note">Larger dots mark No. 1. Open dots mark provisional positions.</p>
      <div className="personal-career-graph">
        <ResponsiveContainer width="100%" height={220}>
          <LineChart data={points} margin={{ left: 0, right: 12, bottom: 4 }}>
            <XAxis dataKey="date" tickFormatter={date => String(date).slice(0, 7)} minTickGap={28} />
            <YAxis reversed domain={[1, 100]} ticks={[1, 25, 50, 75, 100]} width={42} />
            <Tooltip labelFormatter={date => fmt(String(date))} formatter={value => [`#${value}`, "Rank"]} />
            <Line type="linear" dataKey="rank" stroke="var(--color-fg)" connectNulls={false} isAnimationActive={false}
              dot={({ cx, cy, payload, index }) => payload.rank == null ? <g key={index} /> :
                <circle key={index} cx={cx} cy={cy} r={payload.rank === 1 || payload.provisional ? 5 : 3}
                  stroke="var(--color-fg)" fill={payload.provisional ? "var(--color-bg-secondary)" : "var(--color-fg)"} />} />
          </LineChart>
        </ResponsiveContainer>
      </div>
      <ul className="personal-chart-rows" aria-label="Recorded chart positions">{report.frames.map(frame => <li key={frame.start}>
        <Link className="personal-chart-date" to={`/charts?${chartQuery(filters, frame.start)}`}>{fmt(frame.start)}
          {frame.provisional && <small className="chart-status">Provisional</small>}</Link>
        {frame.rows[0] ? <>
          <div className="personal-chart-rank"><b>#{frame.rows[0].rank}</b><ChartMovement row={frame.rows[0]} /></div>
          <div className="personal-chart-numbers"><strong>{frame.rows[0].plays.toLocaleString()} plays</strong><span>{chartRowTime(frame.rows[0])}</span>
            {Boolean(frame.reign) && <small>{frame.reign} consecutive at No. 1</small>}</div>
        </> : <span>Uncharted</span>}
      </li>)}</ul>
    </> : <p>No Top 100 appearances on this page.</p>}
    {pagination}
  </>;
}
