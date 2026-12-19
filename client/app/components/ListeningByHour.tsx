import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "api/api";
import { durationLabels, fetchAnalytics, selectedDurationMS, type AnalyticsHourly } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";
import { formatListeningDuration } from "~/utils/formatListeningDuration";
import HourlyListeningChart, { hourLabel } from "./HourlyListeningChart";
import CardHeader from "./primitives/CardHeader";

type LegacyHourly = { timezone: string; hours: { hour: number; plays: number; seconds: number }[] };

export default function ListeningByHour({ period, analyticsPeriod, metric }: {
  period: string; analyticsPeriod: string; metric: "plays" | "time";
}) {
  const { analytics } = useAppContext();
  const personal = analytics.current.id !== "legacy";
  const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const { data, isPending, isError, error } = useQuery<LegacyHourly | AnalyticsHourly>({
    queryKey: personal
      ? ["analytics", "hourly", analytics.key, analytics.current.id, analyticsPeriod]
      : ["listening-by-hour", period, timezone],
    queryFn: ({ signal }) => personal
      ? fetchAnalytics<AnalyticsHourly>("hourly", analytics.current, new URLSearchParams({ period: analyticsPeriod }), signal)
      : apiFetch<LegacyHourly>("/apis/web/v1/listening-by-hour", { period, tz: timezone }, signal),
    enabled: analytics.ready,
  });
  const minutes = metric === "time";
  const unit = minutes ? "minutes" : "plays";
  const mode = analytics.duration;
  const durationLabel = personal ? `${durationLabels[mode]} duration` : "Minutes";
  const hours = data?.hours.map(hour => {
    const breakdown = "duration" in hour ? hour.duration : null;
    const ms = breakdown ? selectedDurationMS(breakdown, mode) : null;
    const legacyMinutes = "seconds" in hour ? hour.seconds / 60 : null;
    return {
      hour: hour.hour, plays: hour.plays, breakdown,
      value: !minutes ? hour.plays : ms !== null ? Number(ms) / 60_000 : legacyMinutes,
      display: breakdown ? formatListeningDuration(ms)
        : legacyMinutes?.toLocaleString(undefined, { maximumFractionDigits: 1 }),
    };
  }) ?? [];
  const totalPlays = hours.reduce((sum, hour) => sum + hour.plays, 0);
  const measured = hours.reduce((sum, hour) => sum + (hour.breakdown?.measured_events ?? 0), 0);
  const hasDuration = personal ? hours.some(hour => hour.value !== null) : hours.some(hour => (hour.value ?? 0) > 0);

  return (
    <section className="w-full max-w-[900px] min-w-0" aria-label="Listening by hour">
      <CardHeader isOffset>Listening by hour</CardHeader>
      <div className="card p-4 sm:p-6">
        {isPending ? <p role="status">Loading hourly listening…</p> : isError ? (
          <p role="alert" className="error">{error.message}</p>
        ) : (
          <>
            <p className="text-sm text-(--color-fg-secondary) mb-4">
              {personal && `${analytics.current.label} · `}{data.timezone} · {minutes ? durationLabel : "Plays"} by recorded hour
            </p>
            {totalPlays === 0 ? <p>No listens in this period.</p> : minutes && !hasDuration ? (
              <p>{personal ? "No duration evidence for this mode and period." : "No known track durations in this period. Switch to Plays to see hourly activity."}</p>
            ) : (
              <HourlyListeningChart hours={hours} unit={unit} />
            )}
            {personal && totalPlays > 0 && (
              <p className="mt-3 text-sm text-(--color-fg-secondary)">
                {measured.toLocaleString()} of {totalPlays.toLocaleString()} plays measured ({(measured / totalPlays * 100).toLocaleString(undefined, { maximumFractionDigits: 1 })}%).
                {minutes && mode === "hybrid" && " Catalog estimates fill in plays without measurements."}
              </p>
            )}
            {!personal && minutes && totalPlays > 0 && (
              <p className="text-xs text-(--color-fg-secondary) mt-3">
                Estimated from full track durations, assigned to the start hour. Unknown durations count as zero.
              </p>
            )}
            <details className="mt-3 text-sm text-(--color-fg-secondary)">
              <summary className="cursor-pointer">Hourly values ({unit})</summary>
              <table className="w-full mt-2 text-left">
                <caption className="sr-only">Hourly listening in {data.timezone}</caption>
                <thead><tr>
                  <th scope="col">Hour</th><th scope="col">Plays</th><th scope="col">{durationLabel}</th>
                  {personal && <th scope="col">Measured plays</th>}
                </tr></thead>
                <tbody>{hours.map(hour => (
                  <tr key={hour.hour}>
                    <th scope="row">{hourLabel(hour.hour)}</th>
                    <td>{hour.plays.toLocaleString()}</td>
                    <td>{hour.display}</td>
                    {personal && <td>{hour.breakdown?.measured_events.toLocaleString()}</td>}
                  </tr>
                ))}</tbody>
              </table>
              {personal && mode === "hybrid" && (
                <ul className="mt-2">
                  {hours.filter(hour => hour.plays > 0 && hour.breakdown).map(hour => (
                    <li key={hour.hour}>
                      {hourLabel(hour.hour)} · Measured {formatListeningDuration(hour.breakdown!.measured_ms)}
                      {" · Catalog fallback "}{hour.breakdown!.fallback_ms === null ? "none" : formatListeningDuration(hour.breakdown!.fallback_ms)}
                    </li>
                  ))}
                </ul>
              )}
            </details>
          </>
        )}
      </div>
    </section>
  );
}
