import { wrappedSourceLabel } from "~/utils/wrappedMetric";
import { useEffect, useRef, useState } from "react";
import { ArrowDownToLine } from "lucide-react";
import type { WrappedYear } from "api/wrapped";
import type { SongStory } from "../../utils/wrappedStories";
import { createWrappedArtworkCache, exportSizes, renderWrappedPNG, wrappedCollection, wrappedScene, type ExportChapter, type ExportScene, type ExportSelection, type ExportShape } from "../../utils/wrappedExport";
import { WrappedZip } from "../../utils/wrappedZip";

const rankings: ExportChapter = { theme: "summary-rankings", name: "Summary rankings" };
const identity: ExportChapter = { theme: "identity", name: "Listener identity card" };
const awards: ExportChapter = { theme: "summary-awards", name: "Summary awards" };

export function WrappedExports({ report, chapters, current, stories, selection, preview }: {
  report: WrappedYear; chapters: ExportChapter[]; current: ExportChapter; stories: Map<number, SongStory>; selection: ExportSelection;
  preview?: ExportScene;
}) {
  const [shape, setShape] = useState<ExportShape>("portrait");
  const [subject, setSubject] = useState("current");
  const [progress, setProgress] = useState("");
  const [busy, setBusy] = useState(false);
  const controller = useRef<AbortController | null>(null);
  const twoFaces = ["artist-collection", "achievement-collectible"].includes(current.theme);
  useEffect(() => () => {
    controller.current?.abort();
    controller.current = null;
  }, []);

  async function save(zip: boolean) {
    if (controller.current) return;
    const job = new AbortController();
    controller.current = job;
    setBusy(true);
    setProgress("Rendering…");
    const year = report.period.year;
    const prefix = `koito-wrapped-${year}-${shape}`;
    const provenance = report.generation ? `${wrappedSourceLabel(report.sources ?? [])} · Cutoff ${new Intl.DateTimeFormat(undefined, {
      dateStyle: "medium", timeStyle: "medium", timeZone: report.period.timezone,
    }).format(new Date(report.generation.cutoff_exclusive))} (exclusive)` : undefined;
    const cache = zip ? createWrappedArtworkCache(job.signal) : undefined;
    try {
      let file: Blob, name: string;
      if (zip) {
        const archive = new WrappedZip();
        const scenes = wrappedCollection(report, [...chapters, rankings, awards], stories);
        for (const [i, scene] of scenes.entries()) {
          job.signal.throwIfAborted();
          setProgress(`Rendering ${i + 1} of ${scenes.length} images…`);
          const png = await renderWrappedPNG(scene, shape, year, job.signal, report.dataset === "synthetic", cache?.load, provenance);
          cache?.trim();
          await archive.add(`${String(i + 1).padStart(2, "0")}-${scene.name}.png`, png);
        }
        file = archive.finish();
        name = `${prefix}.zip`;
      } else {
        const chapter = subject === "rankings" ? rankings : subject === "awards" ? awards : subject === "identity" ? identity : current;
        const scene = preview && subject === "current" ? preview : wrappedScene(report, chapter, stories, twoFaces && subject === "other-face"
          ? { ...selection, back: !selection.back } : selection);
        file = await renderWrappedPNG(scene, shape, year, job.signal, report.dataset === "synthetic", undefined, provenance);
        name = `${prefix}-${scene.name}.png`;
      }
      job.signal.throwIfAborted();
      const url = URL.createObjectURL(file);
      const link = document.createElement("a");
      link.href = url;
      link.download = name;
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 3000);
      setProgress("Download ready");
    } catch {
      if (!job.signal.aborted) setProgress("Couldn’t render the export. Try again.");
    } finally {
      cache?.dispose();
      if (controller.current === job) {
        controller.current = null;
        setBusy(false);
        if (job.signal.aborted) setProgress("Export canceled.");
      }
    }
  }

  return <details className="wrapped-exports">
    <summary className="wrapped-action"><ArrowDownToLine size={17} /> Export images</summary>
    <div className="wrapped-export-controls">
      <label>Image format<select value={shape} onChange={event => {
        const key = event.target.value as ExportShape;
        if (Object.hasOwn(exportSizes, key)) setShape(key);
      }}>
        {(Object.keys(exportSizes) as ExportShape[]).map(key => (
          <option value={key} key={key}>{key[0].toUpperCase() + key.slice(1)} ({exportSizes[key].join(" × ")})</option>
        ))}
      </select></label>
      <label>Image<select value={subject === "other-face" && !twoFaces ? "current" : subject}
        onChange={event => setSubject(event.target.value)}>
        <option value="current">{preview ? "Selected gallery card" : "Current chapter"}</option>
        {twoFaces && <option value="other-face">Other face of this card</option>}
        <option value="rankings">Rankings summary</option>
        <option value="awards">Awards summary</option>
        {report.totals.plays > 0 && <option value="identity">Listener identity card</option>}
      </select></label>
      <button type="button" className="wrapped-action" disabled={busy} onClick={() => save(false)}>Download PNG</button>
      <button type="button" className="wrapped-action" disabled={busy} onClick={() => save(true)}>Download collection ZIP</button>
      {busy && <button type="button" className="wrapped-action" onClick={() => controller.current?.abort()}>Cancel export</button>}
      <p className="wrapped-caption" aria-live="polite">{progress}</p>
    </div>
  </details>;
}
