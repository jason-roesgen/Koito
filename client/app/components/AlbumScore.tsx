import { useEffect, useState } from "react";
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
  const [result, setResult] = useState<{ score: AlbumScore | null } | { error: true }>();
  useEffect(() => {
    const controller = new AbortController();
    fetch(`/apis/web/v1/album/${albumID}/score`, { signal: controller.signal })
      .then(async response => {
        if (!response.ok) throw new Error("Album Score request failed");
        const score: AlbumScore | null = await response.json();
        if (!controller.signal.aborted) setResult({ score });
      })
      .catch(() => {
        if (!controller.signal.aborted) setResult({ error: true });
      });
    return () => controller.abort();
  }, [albumID]);
  if (!result) return null;
  return (
    <section className="w-full max-w-[750px] border border-(--color-bg-tertiary) bg-(--color-bg-secondary) rounded-lg p-5 space-y-3">
      <h2 className="text-lg font-semibold">Album Score</h2>
      {"error" in result ? <p>Couldn’t load Album Score.</p> : result.score ? (
        <>
          <p><strong className="text-2xl">{albumScoreLabel(result.score.score)}</strong> · All time</p>
          <AlbumScoreBreakdown score={result.score} />
          <p className="text-sm text-(--color-fg-secondary)">Methodology revision {result.score.revision}</p>
        </>
      ) : <p className="text-sm text-(--color-fg-secondary)">A complete Navidrome edition tracklist and matching recorded plays are required.</p>}
    </section>
  );
}
