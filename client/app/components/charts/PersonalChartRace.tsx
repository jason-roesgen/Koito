import { useEffect, useState, type CSSProperties } from "react";
import type { ChartFilters, ChartReport } from "api/personalCharts";
import { chartPeriodLabel } from "~/utils/personalChartDates";
import { ChartIdentity, chartRowTime } from "./ChartParts";

export function PersonalChartRace({ report, filters }: { report: ChartReport; filters: ChartFilters }) {
  const [index, setIndex] = useState(0);
  const [previous, setPrevious] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState(1);
  const last = report.frames.length - 1;
  const frame = report.frames[index];
  useEffect(() => {
    if (!playing || index >= last) return;
    const timer = window.setTimeout(() => {
      setPrevious(index);
      setIndex(index + 1);
      if (index + 1 === last) setPlaying(false);
    }, 1400 / speed);
    return () => clearTimeout(timer);
  }, [playing, index, last, speed]);
  if (!frame) return <p>No chart periods in this range.</p>;
  const jump = (next: number) => {
    setPlaying(false);
    setPrevious(index);
    setIndex(next);
  };
  const rows = frame.rows;
  const previousRows = report.frames[previous]?.rows ?? [];
  const exits = previousRows.filter(row => !rows.some(item => item.id === row.id));
  // Approximate the bar width only. Ranks and display values use exact totals.
  const amount = (row: typeof rows[number]) => filters.rank_by === "time" ? Number(row.duration?.selected_ms ?? row.estimated_seconds) : row.plays;
  const maximum = Math.max(1, ...rows.map(amount));
  const label = chartPeriodLabel(frame.start, filters.period);
  return <div className="personal-chart-race">
    <div className="personal-chart-controls">
      <button disabled={index === 0} onClick={() => jump(index - 1)}>Previous period</button>
      <button disabled={last <= 0} onClick={() => {
        if (index >= last) jump(0);
        setPlaying(!playing);
      }}>{playing ? "Pause race" : "Play race"}</button>
      <button disabled={index >= last} onClick={() => jump(index + 1)}>Next period</button>
      <button disabled={last <= 0} onClick={() => jump(0)}>Restart</button>
      <label>Speed<select value={speed} onChange={e => setSpeed(Number(e.target.value))}>
        <option value={.5}>0.5×</option><option value={1}>1×</option><option value={2}>2×</option>
      </select></label>
    </div>
    <label className="personal-chart-scrubber">Chart timeline<input type="range" min={0} max={last} value={index}
      aria-valuetext={label} disabled={last <= 0} onChange={e => jump(Number(e.target.value))} /></label>
    <h2 aria-live={playing ? "off" : "polite"}>{label} {frame.provisional && <small className="chart-status">Provisional</small>}</h2>
    <p className="personal-chart-note">The race shows the top 10 of each Top 100 chart.</p>
    {!rows.length && <p>No qualifying listens in this period.</p>}
    <ol className="personal-chart-lanes" aria-label={`Top 10 for ${label}`}
      style={{ "--lanes": rows.length } as CSSProperties}>
      {[...rows, ...exits].map((row, i) => {
        const leaving = i >= rows.length;
        return <li key={row.id} data-exit={leaving} aria-hidden={leaving || undefined} inert={leaving || undefined}
          style={{ "--lane": row.rank - 1, "--fill": leaving ? "0%" : `${amount(row) * 100 / maximum}%` } as CSSProperties}>
          <span className="chart-race-bar" aria-hidden="true" />
          <b>#{row.rank}</b><ChartIdentity id={row.id} kind={filters.kind} entry={report.catalog[row.id]} />
          <span>{filters.rank_by === "time" ? chartRowTime(row) : `${row.plays.toLocaleString()} plays`}</span>
        </li>;
      })}
    </ol>
  </div>;
}
