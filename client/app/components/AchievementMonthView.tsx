import { Link, useSearchParams } from "react-router";
import { achievementDate, tierTotal, type AchievementHistory } from "api/achievements";
import CertificationMetricSwitch from "./CertificationMetricSwitch";
import { AchievementLeaders, AchievementTimeline, AwardProgressList, AwardTotals } from "./AchievementLists";

function adjacentMonth(month: string, offset: number) {
  const date = new Date(`${month}-01T00:00:00Z`);
  date.setUTCMonth(date.getUTCMonth() + offset);
  return date.toISOString().slice(0, 7);
}

export function AchievementMonthView({ data, scopeLabel }: { data: AchievementHistory; scopeLabel?: string }) {
  const [params, setParams] = useSearchParams();
  const update = (values: Record<string, string>) => {
    const next = new URLSearchParams(params);
    next.set("page", "1");
    for (const [key, value] of Object.entries(values)) next.set(key, value);
    setParams(next);
  };
  const directory = (view: string) => {
    const next = new URLSearchParams(params);
    next.delete("month");
    next.set("view", view);
    next.set("page", "1");
    return `?${next}`;
  };
  const monthTitle = new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric", timeZone: "UTC" })
    .format(new Date(`${data.month}-01T00:00:00Z`));
  const total = tierTotal(data.earned);
  return <main className="w-11/12 max-w-[1100px] mx-auto py-8 sm:py-12 min-w-0 space-y-5">
    <h1 className="text-3xl sm:text-4xl font-bold">Hall of Fame</h1>
    {scopeLabel && <p className="text-sm">{scopeLabel} · Listening-time awards use catalog estimates.</p>}
    <div><CertificationMetricSwitch value={data.metric} onChange={metric => update({ metric })} /></div>
    <nav className="card flex flex-wrap gap-3 p-2 w-fit" aria-label="Hall of Fame sections">
      <Link to={directory("artists")} className="period-selector px-5 py-2">Artists</Link>
      <Link to={directory("songs")} className="period-selector px-5 py-2">Songs</Link>
      <button type="button" className="period-selector px-5 py-2" disabled aria-pressed="true">History</button>
    </nav>
    <div className="card flex flex-wrap items-center gap-3 p-3" aria-label="Month navigation">
      <button type="button" className="default" disabled={data.month === "0001-01"}
        onClick={() => update({ month: adjacentMonth(data.month, -1) })}>Previous month</button>
      <input type="month" className="rounded-md border p-2 max-w-full bg-(--color-bg)" aria-label="Certification month"
        min="0001-01" max={data.current_month} value={data.month}
        onChange={event => {
          if (event.target.validity.valid && event.target.value) update({ month: event.target.value });
        }} />
      <button type="button" className="default" disabled={data.month >= data.current_month}
        onClick={() => update({ month: adjacentMonth(data.month, 1) })}>Next month</button>
    </div>
    <section className="card p-4 sm:p-6 space-y-3">
      <h2 className="text-xl font-semibold">Awards earned in {monthTitle}</h2>
      <AwardTotals totals={data.earned} label="Awards earned this month" />
      <details>
        <summary>Certifications held at the start of the month</summary>
        <AwardTotals totals={data.held_at_start} label="Certifications held at the start of the month" />
      </details>
      <p className="text-sm text-(--color-fg-secondary)">Dates use {data.timezone}. Collaborations count for every credited artist.</p>
    </section>
    {data.diamonds.length > 0 && <section className="card p-4 sm:p-6 space-y-3">
      <h2 className="text-xl font-semibold">Highest Diamond multipliers</h2>
      <AchievementTimeline events={data.diamonds} data={data} timezone={data.timezone} />
    </section>}
    <section className="card p-4 sm:p-6 space-y-3">
      <h2 className="text-xl font-semibold">Certification timeline</h2>
      {data.timeline.length ? <AchievementTimeline events={data.timeline} data={data} timezone={data.timezone} />
        : <p>{total ? "No awards on this page." : "No new awards this month."}</p>}
      {(data.page > 1 || data.has_next_page) && <div className="flex flex-wrap items-center gap-3 text-sm">
        <button type="button" className="default" disabled={data.page === 1} onClick={() => update({ page: String(data.page - 1) })}>Previous page</button>
        <span>Page {data.page} of {Math.max(1, Math.ceil(total / data.items_per_page))}</span>
        <button type="button" className="default" disabled={!data.has_next_page} onClick={() => update({ page: String(data.page + 1) })}>Next page</button>
      </div>}
    </section>
    <div className="card grid sm:grid-cols-2 gap-6 p-4 sm:p-6"><AchievementLeaders data={data} /></div>
    <section className="card p-4 sm:p-6 space-y-4">
      <h2 className="text-xl font-semibold">Award progress</h2>
      <p className="text-sm text-(--color-fg-secondary)">Recorded through {achievementDate(new Date(Date.parse(data.end_exclusive) - 1000).toISOString(), data.timezone)}.</p>
      <div className="grid sm:grid-cols-2 gap-6">
        <AwardProgressList title="Closest upcoming awards" items={data.upcoming} data={data} metric={data.metric} />
        <AwardProgressList title="Road to Diamond" items={data.road_to_diamond} data={data} metric={data.metric} />
      </div>
    </section>
  </main>;
}
