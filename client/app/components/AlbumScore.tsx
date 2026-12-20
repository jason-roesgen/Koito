import { useQuery } from "@tanstack/react-query";
import { fetchAnalytics, type AnalyticsSource } from "api/analytics";
import { apiFetch } from "api/api";
import { useAppContext } from "~/providers/AppProvider";
import { albumScoreLabel, type AlbumScore } from "api/albumScore";

export function AlbumScoreBreakdown({ score }: { score: AlbumScore }) {
  const percent = (ratio: number) => ratio.toLocaleString(undefined, { style: "percent", maximumFractionDigits: 1 });
  return (
    <dl className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
      <div><dt>Listening frequency</dt><dd>{percent(score.frequency)}</dd></div>
      <div><dt>Track coverage</dt><dd>{score.played_tracks} of {score.edition_tracks} tracks</dd></div>
      <div><dt>Play balance</dt><dd>{percent(score.balance)}</dd></div>
    </dl>
  );
}

export function AlbumScoreCard({ albumID }: { albumID: number }) {
  const { analytics } = useAppContext();
  const { current } = analytics;
  const path = `album/${albumID}/score` as const;
  const { data: score, isPending, isError } = useQuery({
    queryKey: ["analytics", "album-score", analytics.key, current.id, albumID],
    enabled: analytics.ready,
    queryFn: async ({ signal }) => current.id === "legacy"
      ? apiFetch<AlbumScore | null>(`/apis/web/v1/${path}`, undefined, signal)
      : (await fetchAnalytics<{ sources: AnalyticsSource[]; score: AlbumScore | null }>(
          path, current, new URLSearchParams(), signal,
        )).score,
  });
  return (
    <section className="w-full max-w-[750px] border border-(--color-bg-tertiary) bg-(--color-bg-secondary) rounded-lg p-5 space-y-3">
      <h2 className="text-lg font-semibold">Album Score</h2>
      <p className="text-sm text-(--color-fg-secondary)">{current.label} · All-time recorded plays</p>
      {isPending ? <p role="status">Loading Album Score…</p>
        : isError ? <p role="alert">Couldn’t load Album Score.</p> : score ? (
        <>
          <p><strong className="text-2xl">{albumScoreLabel(score.score)}</strong></p>
          <AlbumScoreBreakdown score={score} />
          <p className="text-sm text-(--color-fg-secondary)">Methodology revision {score.revision}</p>
        </>
      ) : <p className="text-sm text-(--color-fg-secondary)">A complete Navidrome edition tracklist and matching recorded plays are required.</p>}
    </section>
  );
}
