import { durationLabels } from "api/analytics";
import { formatListeningDuration } from "~/utils/formatListeningDuration";
import { Link } from "react-router";
import { chartItemPath, type ChartEntity, type ChartFilters, type ChartRow } from "api/personalCharts";
import "./personal-charts.css";

export function ChartSelectors({ value, onChange, includeKind = true }: {
  value: ChartFilters; onChange: (filters: ChartFilters) => void; includeKind?: boolean;
}) {
  return <div className="personal-chart-controls">
    {includeKind && <label>Chart<select value={value.kind} onChange={e => onChange({ ...value, kind: e.target.value as ChartFilters["kind"] })}>
      <option value="songs">Songs</option><option value="artists">Artists</option><option value="albums">Albums</option>
    </select></label>}
    <label>Period<select value={value.period} onChange={e => onChange({ ...value, period: e.target.value as ChartFilters["period"] })}>
      <option value="weekly">Weekly</option><option value="monthly">Monthly</option><option value="yearly">Yearly</option>
    </select></label>
    <label>Rank by<select value={value.rank_by} onChange={e => onChange({ ...value, rank_by: e.target.value as ChartFilters["rank_by"] })}>
      <option value="plays">Recorded plays</option><option value="time">Listening time</option>
    </select></label>
  </div>;
}

export function ChartPagination({ page, size, total, onPage }: {
  page: number; size: number; total: number; onPage: (page: number) => void;
}) {
  const last = Math.max(1, Math.ceil(total / size));
  if (last === 1) return null;
  return <nav className="personal-chart-pagination" aria-label="Results pages">
    <button disabled={page <= 1} onClick={() => onPage(page - 1)}>Previous page</button>
    <span>Page {page} of {last}</span>
    <button disabled={page >= last} onClick={() => onPage(page + 1)}>Next page</button>
  </nav>;
}

export function ChartIdentity({ id, kind, entry }: { id: number; kind: ChartFilters["kind"]; entry?: ChartEntity }) {
  return <Link to={chartItemPath(kind, id)} className="personal-chart-identity">
    {entry?.image ? <img src={entry.image} alt="" loading="lazy" /> : <span className="personal-chart-cover" aria-hidden="true">♪</span>}
    <span><strong>{entry?.name ?? "Unknown recording"}</strong>{entry?.credit && <small>{entry.credit}</small>}</span>
  </Link>;
}

export function ChartMovement({ row }: { row: ChartRow }) {
  const prior = row.previous ? ` · Previously #${row.previous}` : "";
  switch (row.movement) {
    case "up": return <span className="chart-move-up" aria-label={`Up ${row.previous! - row.rank} places${prior}`}>↑ {row.previous! - row.rank}</span>;
    case "down": return <span className="chart-move-down" aria-label={`Down ${row.rank - row.previous!} places${prior}`}>↓ {row.rank - row.previous!}</span>;
    case "same": return <span aria-label={`Unchanged${prior}`}>—</span>;
    case "new": return <span className="chart-status" aria-label="First recorded chart entry">NEW</span>;
    case "reentry": return <span className="chart-status" aria-label="Re-entry">RE</span>;
    default: return <span className="chart-status" aria-label={`Chart exit${prior}`}>EXIT</span>;
  }
}

export const chartTime = (seconds: number) => seconds <= 0 ? "—" :
  seconds < 60 ? `${seconds} sec` : `${Math.floor(seconds / 60).toLocaleString()} min`;


export function chartRowTime(row: ChartRow) {
  if (!row.duration) return `${chartTime(row.estimated_seconds)} estimated`;
  const duration = row.duration;
  const coverage = duration.measured_coverage_percent?.toLocaleString(undefined, { maximumFractionDigits: 1 });
  return `${durationLabels[duration.mode]} ${formatListeningDuration(duration.selected_ms)} · ${coverage ?? "0"}% measured`;
}
