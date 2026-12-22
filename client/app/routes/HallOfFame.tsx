import { certificationTotal, type CertificationMetric, type HallOfFame as HallData } from "api/certifications";
import { Form, Link, useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { fetchAnalytics, type AnalyticsSource } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";
import { AwardBadge, CertificationDate } from "~/components/CertificationBoard";
import CertificationMetricSwitch from "~/components/CertificationMetricSwitch";
import HallSongAwardHistory from "~/components/HallSongAwardHistory";
import Image from "~/components/primitives/Image";
import { AchievementMonthView } from "~/components/AchievementMonthView";
import type { AchievementHistory } from "api/achievements";

export default function HallOfFame() {
    const { analytics } = useAppContext();
    const [params, setParams] = useSearchParams();
    const scopeKey = `${analytics.key ?? ""}:${analytics.current.id}`;
    const [previousScope, setPreviousScope] = useState<string>();
    const changing = previousScope !== undefined && previousScope !== scopeKey;
    const personal = analytics.current.id !== "legacy";
    const history = params.get("view") === "history";

    useEffect(() => {
        if (!analytics.ready) return;
        if (changing && params.get("page") !== "1" && params.has("page")) {
            const next = new URLSearchParams(params);
            next.set("page", "1");
            setParams(next, { replace: true });
        }
        setPreviousScope(scopeKey);
    }, [analytics.ready, changing, params, scopeKey, setParams]);

    const filters = new URLSearchParams();
    const allowed = history ? ["month", "metric", "page"] : ["view", "q", "tier", "sort", "order", "metric", "page"];
    for (const key of allowed) {
        const value = params.get(key);
        if (value) filters.set(key, value);
    }
    if (history) filters.set("tz", Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC");

    const query = useQuery<{ history: AchievementHistory } | { directory: HallData }>({
        queryKey: ["analytics", "hall-of-fame", scopeKey, history, filters.toString()],
        enabled: analytics.ready && !changing,
        queryFn: async ({ signal }) => {
            const path = history ? "hall-of-fame/history" : "hall-of-fame";
            if (personal) return history
                ? { history: await fetchAnalytics<AchievementHistory & { sources: AnalyticsSource[] }>(path, analytics.current, filters, signal) }
                : { directory: await fetchAnalytics<HallData & { sources: AnalyticsSource[] }>(path, analytics.current, filters, signal) };
            const res = await fetch(`/apis/web/v1/${path}?${filters}`, { signal });
            if (!res.ok) throw new Error("Could not load Hall of Fame.");
            return history ? { history: await res.json() } : { directory: await res.json() };
        },
    });
    if (changing || !analytics.ready || query.isPending || query.isError) return (
        <main className="w-11/12 max-w-[1100px] mx-auto py-8 sm:py-12">
            <h1 className="text-3xl sm:text-4xl font-bold">Hall of Fame</h1>
            {query.isError ? <p role="alert">{query.error.message}</p> : <p role="status">Loading certifications…</p>}
        </main>
    );
    return "history" in query.data
        ? <AchievementMonthView data={query.data.history} scopeLabel={analytics.current.label} />
        : <HallDirectory key={scopeKey} data={query.data.directory} scopeLabel={analytics.current.label} />;
}

function HallDirectory({ data, scopeLabel }: { data: HallData; scopeLabel: string }) {
    const [params, setParams] = useSearchParams();
    const view = params.get("view") === "songs" ? "songs" : "artists";
    const tier = params.get("tier") || "";
    const metric: CertificationMetric = params.get("metric") === "time" ? "time" : "plays";
    const showSingleSongHistory =
        view === "songs" && data.total_record_count === 1 && !!params.get("q")?.trim();
    const update = (values: Record<string, string>) => {
        const next = new URLSearchParams(params);
        next.set("page", "1");
        for (const [key, value] of Object.entries(values)) value ? next.set(key, value) : next.delete(key);
        setParams(next);
    };
    const pages = Math.max(1, Math.ceil(data.total_record_count / data.items_per_page));
    return (
        <main className="w-11/12 max-w-[1100px] mx-auto py-8 sm:py-12 min-w-0">
            <h1 className="text-3xl sm:text-4xl font-bold">Hall of Fame</h1>
            <p className="mt-3 text-(--color-fg-secondary)">
                {scopeLabel} · Lifetime certification history
            </p>
            <div className="mt-6"><CertificationMetricSwitch value={metric} onChange={value => update({ metric: value })} /></div>
            <div className="grid grid-cols-2 sm:grid-cols-5 gap-3 my-6" aria-label="All-time certification totals">
                {[
                    ["Certified songs", data.certified_songs],
                    ["Certified artists", data.certified_artists],
                    ["📀 Gold songs", data.counts.gold],
                    ["💿 Platinum songs", data.counts.platinum],
                    ["💎 Diamond songs", data.counts.diamond],
                ].map(([label, value]) => (
                    <div className="card p-4" key={label}>
                        <p className="text-2xl font-semibold">{value.toLocaleString()}</p>
                        <p className="text-sm text-(--color-fg-secondary)">{label}</p>
                    </div>
                ))}
            </div>
            <p className="text-sm text-(--color-fg-secondary)">
                Each song counts once under its current certificate. Collaborations count for every credited artist.
                Counters use the selected source and award metric. Listening-time awards use catalog estimates.
            </p>
            <nav aria-label="Hall of Fame sections" className="card flex flex-wrap gap-3 my-4 w-fit p-2">
                {(["artists", "songs"] as const).map(tab => (
                    <button
                        key={tab}
                        className="period-selector capitalize px-5 py-2"
                        disabled={view === tab}
                        aria-pressed={view === tab}
                        onClick={() => update({ view: tab })}
                    >
                        {tab}
                    </button>
                ))}
                <button type="button" className="period-selector px-5 py-2" onClick={() => update({ view: "history" })}>
                    History
                </button>
            </nav>
            <div className="card p-4 flex flex-wrap items-end gap-4">
                <Form method="get" className="flex gap-2 items-end min-w-0 flex-wrap" key={params.toString()}>
                    <input type="hidden" name="view" value={view} />
                    <input type="hidden" name="tier" value={tier} />
                    <input type="hidden" name="metric" value={metric} />
                    <input type="hidden" name="sort" value={params.get("sort") || "count"} />
                    <input type="hidden" name="order" value={params.get("order") || "desc"} />
                    <label className="flex flex-col gap-2">
                        Search {view}
                        <input
                            type="text"
                            className="max-w-full w-52 p-2 rounded-(--border-radius) bg-(--color-bg)"
                            name="q"
                            maxLength={200}
                            defaultValue={params.get("q") || ""}
                            placeholder={view === "artists" ? "Artist name" : "Song or artist"}
                        />
                    </label>
                    <button type="submit" className="default">
                        Search
                    </button>
                </Form>
                <label className="flex flex-col gap-2">
                    Current tier
                    <select
                        className="p-2 border rounded-(--border-radius) bg-(--color-bg)"
                        value={tier}
                        onChange={e => update({ tier: e.target.value })}
                    >
                        <option value="">All tiers</option>
                        <option value="gold">Gold</option>
                        <option value="platinum">Platinum</option>
                        <option value="diamond">Diamond</option>
                    </select>
                </label>
                <label className="flex flex-col gap-2">
                    Sort by
                    <select
                        className="p-2 border rounded-(--border-radius) bg-(--color-bg)"
                        value={params.get("sort") || "count"}
                        onChange={e => update({ sort: e.target.value })}
                    >
                        <option value="count">
                            {view === "artists" ? (tier ? "Songs in selected tier" : "Certified songs") : metric === "time" ? "Estimated listening time" : "Plays"}
                        </option>
                        <option value="name">Name</option>
                        <option value="date">{view === "artists" ? "Latest current award" : "Date earned"}</option>
                    </select>
                </label>
                <label className="flex flex-col gap-2">
                    Order
                    <select
                        className="p-2 border rounded-(--border-radius) bg-(--color-bg)"
                        value={params.get("order") || "desc"}
                        onChange={e => update({ order: e.target.value })}
                    >
                        <option value="desc">Descending</option>
                        <option value="asc">Ascending</option>
                    </select>
                </label>
            </div>
            <p className="text-sm mt-5 text-(--color-fg-secondary)" role="status">
                {data.total_record_count.toLocaleString()} matching {view}
            </p>
            {data.total_record_count === 0 ? (
                <div className="card p-6 mt-4">
                    No certified {view} match these filters. Songs earn their first Gold at {metric === "time" ? "500 estimated minutes" : "200 plays"}.
                </div>
            ) : view === "artists" ? (
                <ul className="flex flex-col gap-3 mt-4">
                    {data.artists.map(artist => (
                        <li key={artist.id} className="card p-4 flex gap-4 items-start sm:items-center flex-wrap">
                            <Link to={`/artist/${artist.id}`} className="shrink-0">
                                <Image src={artist.image.small} size={56} alt={artist.name} lazy />
                            </Link>
                            <div className="flex-1 min-w-0">
                                <Link to={`/artist/${artist.id}`} className="font-semibold hover:underline break-words">
                                    {artist.name}
                                </Link>
                                <p className="text-sm mt-1">
                                    {artist.certified_songs.toLocaleString()} certified songs
                                </p>
                                <p className="text-xs mt-1 text-(--color-fg-secondary)">
                                    Latest current award: <CertificationDate value={artist.reached_at} />
                                </p>
                            </div>
                            <div
                                className="flex flex-wrap gap-x-5 gap-y-2 text-sm"
                                aria-label="Current song certificates"
                            >
                                <span>📀 {artist.counts.gold.toLocaleString()} Gold</span>
                                <span>💿 {artist.counts.platinum.toLocaleString()} Platinum</span>
                                <span>💎 {artist.counts.diamond.toLocaleString()} Diamond</span>
                            </div>
                        </li>
                    ))}
                </ul>
            ) : (
                <ul className="flex flex-col gap-3 mt-4">
                    {data.songs.map(song => (
                        <li key={song.track_id} className="card p-4 flex gap-4 items-start flex-wrap">
                            <Link to={`/track/${song.track_id}`} className="shrink-0">
                                <Image src={song.image.small} size={56} alt={song.title} lazy />
                            </Link>
                            <div className="flex-1 min-w-0">
                                <Link
                                    to={`/track/${song.track_id}`}
                                    className="font-semibold hover:underline break-words"
                                >
                                    {song.title}
                                </Link>
                                <div className="text-sm mt-1">
                                    {song.artists.map((artist, i) => (
                                        <span key={artist.id}>
                                            {i > 0 && ", "}
                                            <Link to={`/artist/${artist.id}`} className="hover:underline">
                                                {artist.name}
                                            </Link>
                                        </span>
                                    ))}
                                </div>
                                <p className="text-sm mt-1 text-(--color-fg-secondary)">
                                    {certificationTotal(song, metric)} ·{" "}
                                    <CertificationDate value={song.current.reached_at} />
                                </p>
                            </div>
                            <AwardBadge award={song.current} />
                            <HallSongAwardHistory
                                key={`${metric}-${showSingleSongHistory}`}
                                trackId={song.track_id}
                                metric={metric}
                                defaultOpen={showSingleSongHistory}
                            />
                        </li>
                    ))}
                </ul>
            )}
            <nav aria-label="Result pages" className="flex justify-center flex-wrap items-center gap-4 mt-6 text-sm">
                <button
                    className="default"
                    disabled={data.current_page <= 1}
                    onClick={() => update({ page: String(data.current_page - 1) })}
                >
                    Previous page
                </button>
                <span>
                    Page {data.current_page} of {pages}
                </span>
                <button
                    className="default"
                    disabled={!data.has_next_page}
                    onClick={() => update({ page: String(data.current_page + 1) })}
                >
                    Next page
                </button>
            </nav>
            <p className="text-xs mt-6 text-(--color-fg-secondary)">
                {metric === "time"
                    ? "Gold: 500 min · Platinum: 1,000 min · Diamond: every 2,500 min. Time uses the stored track duration per play. Missing durations add no time."
                    : "Gold: 200 plays · Platinum: 400 · Diamond: 1,000. Current certificates follow each completed 200-play step. Diamond takes priority at shared thresholds."}
                {" "}Dates use your local timezone. Imports and corrections can change awards.
            </p>
        </main>
    );
}
