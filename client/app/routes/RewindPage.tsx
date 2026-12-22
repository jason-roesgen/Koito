import { useQuery } from "@tanstack/react-query";
import { durationLabels, fetchAnalytics, type AnalyticsRankings, type AnalyticsTrends } from "api/analytics";
import Rewind, { type RewindDisplayStats } from "~/components/rewind/Rewind";
import { type RewindStats } from "api/api";
import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router";
import { getRewindParams } from "~/utils/utils";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useAppContext } from "~/providers/AppProvider";

const months = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];

const parseParams = (
  params: URLSearchParams,
): { year: number; month?: number } => {
  const rawYear = params.get("year");
  const rawMonth = params.get("month");

  if (!rawYear && !rawMonth) return getRewindParams();
  if (rawYear && rawMonth)
    return { year: parseInt(rawYear), month: parseInt(rawMonth) };
  if (rawYear) return { year: parseInt(rawYear) };

  const month = parseInt(rawMonth!);
  const now = new Date();
  const currentYear = now.getFullYear();
  const currentMonth = now.getMonth() + 1;
  return { year: month <= currentMonth ? currentYear : currentYear - 1, month };
};

export default function RewindPage() {
  const location = useLocation();
  const navigate = useNavigate();
  const { firstActivity, analytics } = useAppContext();
  const search = new URLSearchParams(location.search);
  const isYtd = search.get("period") === "ytd";
  const { year: loadedYear, month: loadedMonth } = isYtd ? { year: new Date().getFullYear(), month: undefined } : parseParams(search);
  const rankBy = search.get("rank_by") === "time" ? "time" : "plays";
  const personal = analytics.current.id !== "legacy";
  const mode = rankBy === "time" ? analytics.duration : "estimated";
  const key = ["analytics", "rewind", analytics.key, analytics.current.id, isYtd, loadedYear, loadedMonth];
  const calendar = new URLSearchParams();
  if (isYtd) calendar.set("period", "ytd");
  else {
    calendar.set("year", String(loadedYear));
    if (loadedMonth) calendar.set("month", String(loadedMonth));
  }
  const title = isYtd ? `Your ${loadedYear} Year to Date`
    : `Your ${loadedMonth && months[loadedMonth - 1] ? months[loadedMonth - 1] + " " : ""}${loadedYear} Rewind`;

  const history = useQuery({
    queryKey: [...key, "trends"],
    enabled: analytics.ready && personal,
    queryFn: ({ signal }) => {
      const filters = new URLSearchParams(calendar);
      filters.set("step", loadedMonth ? "day" : "month");
      return fetchAnalytics<AnalyticsTrends>("trends", analytics.current, filters, signal);
    },
  });
  const trends = history.data;
  const ranked = useQuery({
    queryKey: [...key, "ranking", trends?.from, trends?.to, rankBy, mode],
    enabled: personal && !!trends?.duration.events && !history.isError,
    queryFn: async ({ signal }) => {
      const result = await fetchAnalytics<AnalyticsRankings>("rankings", analytics.current, new URLSearchParams({
        from: String(trends!.from), to: String(trends!.to),
        limit: "5", rank_by: rankBy, duration_mode: mode,
      }), signal);
      if (result.rank_by !== rankBy || result.duration_mode !== mode) throw new Error("The returned ranking did not match the selection.");
      return result.rankings;
    },
  });
  const legacy = useQuery({
    queryKey: ["rewind", isYtd, loadedYear, loadedMonth, rankBy],
    enabled: analytics.ready && !personal,
    queryFn: async ({ signal }) => {
      const filters = new URLSearchParams(calendar);
      filters.set("rank_by", rankBy);
      if (isYtd) {
        const now = new Date();
        filters.delete("period");
        filters.set("from", String(Math.floor(new Date(now.getFullYear(), 0, 1).getTime() / 1000)));
        filters.set("to", String(Math.floor(now.getTime() / 1000)));
      }
      const response = await fetch(`/apis/web/v1/summary?${filters}`, { signal });
      if (!response.ok) throw new Error("Could not load Rewind.");
      const summary: RewindStats = await response.json();
      return { ...summary, title };
    },
  });
  const reportTitle = isYtd && personal && trends ? `Your ${trends.from_date.slice(0, 4)} Year to Date` : title;
  const stats: RewindDisplayStats | undefined = !personal ? legacy.data : trends && {
    title: reportTitle, top_artists: ranked.data?.artists?.items ?? [], top_albums: ranked.data?.albums?.items ?? [],
    top_tracks: ranked.data?.tracks?.items ?? [], plays: trends.duration.events,
    minutes_listened: 0, avg_minutes_listened_per_day: 0,
    avg_plays_per_day: trends.duration.events / trends.calendar_days,
    unique_tracks: trends.unique.tracks, unique_albums: trends.unique.albums, unique_artists: trends.unique.artists,
    new_tracks: trends.first_recorded.tracks, new_albums: trends.first_recorded.albums, new_artists: trends.first_recorded.artists,
  };
  const loading = !analytics.ready || (personal ? history.isPending || (!!trends?.duration.events && ranked.isPending) : legacy.isPending);
  const error = personal ? history.error ?? ranked.error : legacy.error;
  const [year, setYear] = useState(loadedYear);
  const [month, setMonth] = useState(loadedMonth);
  const [showYearly, setShowYearly] = useState(
    !loadedMonth || loadedMonth === 0,
  );
  const [showTime, setShowTime] = useState(false);

  useEffect(() => {
    setYear(loadedYear);
    setMonth(loadedMonth);
    setShowYearly(!loadedMonth);
  }, [loadedYear, loadedMonth, isYtd]);

  const updateParams = (updates: Record<string, string | null>) => {
    const nextParams = new URLSearchParams(location.search);
    for (const [key, val] of Object.entries(updates)) {
      val !== null ? nextParams.set(key, val) : nextParams.delete(key);
    }
    navigate(`/rewind?${nextParams.toString()}`, { replace: false });
  };

  const navigateMonth = (newMonth: number) => {
    setMonth(newMonth);
    updateParams({ period: null, year: year.toString(), month: newMonth.toString() });
  };

  const navigateYear = (direction: "prev" | "next") => {
    setYear(direction === "next" ? year + 1 : year - 1);
  };

  // month is 0-indexed (array index), matching JS Date convention
  function isFuture(month: number, year: number) {
    return new Date(year, month + 1) > new Date();
  }

  function isBeforeFirstActivity(month: number, year: number) {
    return !!firstActivity && new Date(year, month + 1) < firstActivity;
  }

  function isUnavailable(monthIndex: number, year: number) {
    return (
      isFuture(monthIndex, year) || isBeforeFirstActivity(monthIndex, year)
    );
  }

  const pgTitle = `${reportTitle} - Koito`;

  return (
    <div className="w-full min-h-screen">
      <title>{pgTitle}</title>
      <meta property="og:title" content={pgTitle} />
      <meta name="description" content={pgTitle} />
      <div className="flex flex-col lg:flex-row items-center lg:items-start lg:mt-15 mt-5 gap-10 w-19/20 mx-auto px-5 md:px-10">
        <div className="flex flex-col items-start gap-4">
          <div className="flex flex-col items-center gap-4 mt-4 sm:mt-14 w-[250px] mx-auto">
            {!isYtd && !showYearly && (
              <>
                <div className="flex items-center gap-6 justify-around">
                  <button
                    onClick={() => navigateYear("prev")}
                    className="p-2 disabled:opacity-0"
                    disabled={
                      new Date(year - 1, month || 0) > new Date() ||
                      (firstActivity && year - 1 < firstActivity.getFullYear())
                    }
                  >
                    <ChevronLeft size={20} />
                  </button>
                  <p className="font-medium text-xl text-center w-30">{year}</p>
                  <button
                    onClick={() => navigateYear("next")}
                    className="p-2 disabled:opacity-0"
                    disabled={isFuture(0, year + 1)}
                  >
                    <ChevronRight size={20} />
                  </button>
                </div>
                <div className="grid grid-cols-2 gap-2">
                  {months.map((m, i) => {
                    const isSelected =
                      month !== undefined &&
                      i === month - 1 &&
                      loadedYear === year;
                    const unavailable = isUnavailable(i, year);
                    return (
                      <button
                        key={m}
                        className={`px-12 py-2 rounded-(--border-radius)
                          ${isSelected ? "card" : "border-1 border-(--color-bg)"}
                          ${unavailable ? "color-fg-tertiary" : "hover:bg-(--color-bg-secondary)"}
                        `}
                        onClick={() => navigateMonth(i + 1)}
                        disabled={unavailable || isSelected}
                      >
                        {m.substring(0, 3)}
                      </button>
                    );
                  })}
                </div>
              </>
            )}
            {!isYtd && showYearly && firstActivity && (
              <div className="grid grid-cols-2 gap-2">
                {Array.from(
                  {
                    length: Math.max(0, new Date().getFullYear() - firstActivity.getFullYear() + 1),
                  },
                  (_, index) => firstActivity.getFullYear() + index,
                ).map((y) => (
                  <button
                    key={y}
                    className={`px-10 py-2 rounded-(--border-radius) hover:bg-(--color-bg-secondary)
                      ${y === year && !month ? "card" : "border-1 border-(--color-bg)"}
                    `}
                    onClick={() => {
                      setYear(y);
                      setMonth(undefined);
                      updateParams({ period: null, year: y.toString(), month: null });
                    }}
                    disabled={(!month || month === 0) && y === year}
                  >
                    {y}
                  </button>
                ))}
              </div>
            )}
            <div className="flex flex-col gap-2 w-full">
              <label htmlFor="rewind-ranking">Rank by</label>
              <select
                id="rewind-ranking"
                className="p-2 border rounded-(--border-radius) bg-(--color-bg)"
                value={rankBy}
                onChange={event => updateParams({ rank_by: event.target.value })}
              >
                <option value="plays">Plays</option>
                <option value="time">Listening time</option>
              </select>
              {rankBy === "time" && (
                <p className="text-sm text-(--color-fg-secondary)">
                  {personal ? `${durationLabels[analytics.duration]} listening time · ${analytics.current.label}` : "Estimated from track durations per play. Unknown durations count as zero."}
                </p>
              )}
            </div>
            <div className="flex items-center gap-2">
              <input
                id="show-time-checkbox"
                type="checkbox"
                checked={showTime || rankBy === "time"}
                disabled={rankBy === "time"}
                onChange={(e) => setShowTime(e.target.checked)}
              />
              <label htmlFor="show-time-checkbox">Show time listened?</label>
            </div>
          </div>
        </div>
        <div className="flex flex-col items-center gap-4">
          <div className="flex flex-wrap justify-center gap-6 w-full mb-4">
            <button
              className="period-selector"
              onClick={() => {
                setShowYearly(false);
                if (isYtd) {
                  const now = new Date();
                  const previous = new Date(now.getFullYear(), now.getMonth() - 1, 1);
                  updateParams({ period: null, year: String(previous.getFullYear()), month: String(previous.getMonth() + 1) });
                }
              }}
              disabled={!isYtd && !showYearly}
            >
              MONTHLY
            </button>
            <button
              className="period-selector"
              onClick={() => {
                setShowYearly(true);
                if (isYtd) updateParams({ period: null, year: String(new Date().getFullYear() - 1), month: null });
              }}
              disabled={!isYtd && showYearly}
            >
              YEARLY
            </button>
            <button
              className="period-selector"
              onClick={() => navigate(`/rewind?period=ytd&rank_by=${rankBy}`)}
              disabled={isYtd}
            >
              YEAR TO DATE
            </button>
          </div>
          {isYtd && (
            <p className="text-sm text-(--color-fg-secondary) text-center">
              January 1 – {(trends ? new Date(trends.to_date) : new Date()).toLocaleDateString(undefined, {
                year: "numeric", month: "long", day: "numeric", timeZone: trends ? "UTC" : undefined,
              })}
              {trends ? ` · ${trends.timezone} · Through the time this summary loaded` : " · Your local timezone · Through the time this summary loaded"}
            </p>
          )}
          {personal && <p className="text-sm">{analytics.current.label} · First recorded in this source selection</p>}
          {error ? <p role="alert">{error.message}</p> : loading ? <p role="status">Loading Rewind…</p>
            : stats && <Rewind stats={stats} personal={personal ? trends : undefined} mode={personal ? analytics.duration : undefined}
              rankBy={rankBy} includeTime={showTime || rankBy === "time"} />}
        </div>
      </div>
    </div>
  );
}
