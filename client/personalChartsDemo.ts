import type { AnalyticsSource, DurationBreakdown, DurationMode } from "./api/analytics";
import type { Album, Artist, Track } from "./api/api";
import type { ChartCareer, ChartEntity, ChartFilters, ChartFrame, ChartRecord, ChartReport, ChartRow } from "./api/personalCharts";
import { chartStart, stepPersonalChart } from "./app/utils/personalChartDates.ts";

type DemoListen = { time: string; track: Track };
type Totals = { id: number; plays: number; estimated_seconds: number; evidence?: DemoListen[] };
type DemoScope = {
  source: (row: DemoListen) => AnalyticsSource | undefined;
  summarize: (rows: DemoListen[], mode: DurationMode) => DurationBreakdown;
};

export function personalChartsDemo(now: Date, history: DemoListen[], albums: Album[], artists: Artist[], duration: (track: Track) => number) {
  return (params: URLSearchParams, scope?: DemoScope): ChartReport => {
    const kind = (params.get("kind") || "songs") as ChartFilters["kind"];
    const period = (params.get("period") || "weekly") as ChartFilters["period"];
    const metric = params.get("rank_by") || "plays";
    const byTime = metric === "time";
    const sources = [...new Set(params.getAll("source"))].sort() as AnalyticsSource[];
    const requestedDuration = params.get("duration_mode") ?? "estimated";
    if (scope && (params.getAll("source").length > 8 || sources.some(source => !["navidrome", "spotify", "unknown"].includes(source)) ||
      !["estimated", "measured", "hybrid"].includes(requestedDuration) ||
      [...params.keys()].some(key => key !== "source" && (!["kind", "period", "rank_by", "duration_mode", "view", "movement", "tz", "page", "limit", "id", "at", "from", "to"].includes(key) || params.getAll(key).length !== 1)))) {
      throw new Error("Invalid personal chart filters");
    }
    const mode = (scope && byTime ? requestedDuration : "estimated") as DurationMode;

    const view = params.get("view") || "standings";
    const timezone = params.get("tz") || Intl.DateTimeFormat().resolvedOptions().timeZone;
    const limit = Number(params.get("limit") || 25), page = Number(params.get("page") || 1);
    const target = Number(params.get("id"));
    const from = params.get("from") || "", to = params.get("to") || "";
    if (!["songs", "artists", "albums"].includes(kind) || !["weekly", "monthly", "yearly"].includes(period) ||
        !["plays", "time"].includes(metric) || !["standings", "history", "records", "leaders", "race"].includes(view))
      throw new Error("invalid chart kind, period, metric or view");
    if (!Number.isInteger(limit) || limit < 1 || limit > 100 || !Number.isInteger(page) || page < 1 || page > 10000)
      throw new Error("Invalid chart options");
    const fmt = new Intl.DateTimeFormat("en-CA", { timeZone: timezone, year: "numeric", month: "2-digit", day: "2-digit" });
    const current = chartStart(fmt.format(now), period);
    const at = params.get("at") || current;
    if ([at, from, to].some(date => date && (chartStart(date, period) !== date || date > current)) || from && to && from > to)
      throw new Error("Invalid chart dates");
    const raceEnd = to || current;
    const raceDefault = stepPersonalChart(raceEnd, period, -23);
    if (view === "race" && from && from < stepPersonalChart(raceEnd, period, -59)) throw new Error("A race can include up to 60 periods");

    const report: ChartReport = { methodology_revision: 1, timezone, as_of: now.toISOString(), current,
      page, total: 0, frames: [], catalog: {}, ...(scope ? { sources, duration_mode: mode } : {}) };
    const buckets = new Map<string, Map<number, Totals>>();
    const catalog: Record<number, ChartEntity> = {};
    let first = current;
    for (const row of history) {
      if (Math.floor(Date.parse(row.time) / 1000) > Math.floor(+now / 1000) ||
          (scope && sources.length && !sources.includes(scope.source(row)!))) continue;
      const start = chartStart(fmt.format(new Date(row.time)), period);
      if (start < first) first = start;
      if (!buckets.has(start)) buckets.set(start, new Map());
      const counts = buckets.get(start)!;
      const track = row.track;
      const entities = kind === "songs" ? [track] : kind === "artists"
        ? track.artists.map(credit => artists.find(artist => artist.id === credit.id)!)
        : [albums.find(album => album.id === track.album_id)!];
      for (const item of entities) {
        const total: Totals = counts.get(item.id) ?? { id: item.id, plays: 0, estimated_seconds: 0 };
        if (scope && byTime) (total.evidence ??= []).push(row);
        total.plays++;
        total.estimated_seconds += Math.max(0, duration(track));
        counts.set(item.id, total);
        catalog[item.id] ??= {
          name: "name" in item ? item.name : item.title,
          image: item.image.small,
          credit: "artists" in item ? item.artists.map(artist => artist.name).join(", ") : undefined,
        };
      }
    }
    report.first = buckets.size ? first : undefined;
    const raceStart = from || (first > raceEnd ? raceEnd : first > raceDefault ? first : raceDefault);
    const step = (date: string) => stepPersonalChart(date, period, 1);
    const end = view === "standings" ? at : view === "race" ? raceEnd :
      view === "records" ? stepPersonalChart(current, period, -1) : to || current;
    const start = view === "race" ? raceStart : view === "standings" && at < first ? at : first;
    const careers = new Map<number, ChartCareer & { runStart?: string; reignStart?: string }>();
    const recordGroups = new Map<string, ChartRecord[]>();
    function record(row: ChartRecord) {
      if (view !== "records" || row.value <= 0) return;
      const prior = recordGroups.get(row.kind) ?? [];
      const better = row.kind === "debut" ? row.value < prior[0]?.value : row.value > prior[0]?.value;
      if (!prior.length || better) recordGroups.set(row.kind, [row]);
      else if (row.value === prior[0].value) prior.push(row);
    }
    let previous: ChartRow[] = [];
    let previousLeader = 0, reign = 0;
    const frames: ChartFrame[] = [];
    for (let date = start; date <= end; date = step(date)) {
      const provisional = date === current;
      const ranked = [...(buckets.get(date)?.values() ?? [])].map(({ evidence, ...row }) => {
        const duration = evidence && scope?.summarize(evidence, mode);
        const score = byTime ? (duration ? duration.selected_ms : String(row.estimated_seconds * 1000)) : String(row.plays);
        return { row, duration, score };
      }).filter(({ score }) => score !== null && (!byTime || mode !== "estimated" || score !== "0"))
        .sort((a, b) => {
          const left = BigInt(a.score!), right = BigInt(b.score!);
          return left === right ? a.row.id - b.row.id : left > right ? -1 : 1;
        }).slice(0, 100)
        .map(({ row, duration }) => ({ ...row, ...(duration ? { duration } : {}) }));
      const prior = new Map(previous.map(row => [row.id, row.rank]));
      const all = ranked.map((total, i): ChartRow => {
        const rank = i + 1;
        const last = prior.get(total.id);
        const career = careers.get(total.id) ?? { periods: 0, current_run: 0, longest_run: 0,
          number_ones: 0, current_reign: 0, longest_reign: 0, reentries: 0 };
        const movement = last ? rank < last ? "up" : rank > last ? "down" : "same" : career.debut ? "reentry" : "new";
        if (provisional && view === "history" && total.id === target) {
          career.provisional_appearance = true;
          careers.set(total.id, career);
        }
        if (!provisional) {
          const point = { rank, period: date };
          career.debut ??= point;
          if (!career.peak || rank < career.peak.rank) career.peak = point;
          career.latest = point;
          career.periods++;
          if (career.current_run++ === 0) career.runStart = date;
          career.longest_run = Math.max(career.longest_run, career.current_run);
          if (movement === "reentry") career.reentries++;
          if (rank === 1) {
            career.first_number_one ??= date;
            career.number_ones++;
            if (career.current_reign++ === 0) career.reignStart = date;
            career.longest_reign = Math.max(career.longest_reign, career.current_reign);
          } else career.current_reign = 0;
          careers.set(total.id, career);
          record({ kind: "run", id: total.id, value: career.current_run, period: date, from: career.runStart });
          record({ kind: "reign", id: total.id, value: career.current_reign, period: date, from: career.reignStart });
          if (movement === "new") record({ kind: "debut", id: total.id, value: rank, period: date, rank });
          if (last && last !== rank) record({ kind: rank < last ? "climb" : "fall", id: total.id,
            value: Math.abs(rank - last), period: date, rank, previous: last });
        }
        return { ...total, rank, previous: last, movement, periods: career.periods, peak: career.peak?.rank ?? 0 };
      });
      const present = new Set(all.map(row => row.id));
      const exits = previous.filter(row => !present.has(row.id)).map((row): ChartRow => {
        const career = careers.get(row.id);
        if (career && !provisional) career.current_run = career.current_reign = 0;
        return { ...row, rank: 0, previous: row.rank, peak: 0, periods: 0, movement: "exit" };
      });
      previous = all;
      const leader = all[0]?.id || 0;
      reign = leader ? previousLeader === leader ? reign + 1 : 1 : 0;
      previousLeader = leader;
      const frame = { start: date, end_exclusive: step(date), provisional, rows: all, reign };
      if (view === "standings" && date === at) {
        const moves = (movement: ChartRow["movement"]) => all.filter(row => row.movement === movement);
        const best = (movement: "up" | "down") => moves(movement).sort((a, b) =>
          Math.abs(b.previous! - b.rank) - Math.abs(a.previous! - a.rank))[0];
        report.highlights = { leader: all[0], climb: best("up"), fall: best("down"),
          debut: moves("new")[0], return: moves("reentry")[0], new: moves("new").length,
          returning: moves("reentry").length, exited: exits.length };
        const movement = params.get("movement");
        const candidates = movement === "exit" ? exits : movement ? all.filter(row => row.movement === movement) : all;
        report.total = candidates.length;
        report.page = Math.min(page, Math.max(1, Math.ceil(report.total / limit)));
        report.frames = [{ ...frame, rows: candidates.slice((report.page - 1) * limit, report.page * limit) }];
      } else if (view === "race") frames.push({ ...frame, rows: all.slice(0, 10) });
      else if (view === "leaders" && date >= from) frames.push({ ...frame, rows: all.slice(0, 1) });
      else if (view === "history" && date >= from) frames.push({
        ...frame, rows: all.filter(row => row.id === target), reign: leader === target ? reign : 0,
      });
    }
    if (view === "history") report.career = careers.get(target) ?? { periods: 0, current_run: 0, longest_run: 0,
      number_ones: 0, current_reign: 0, longest_reign: 0, reentries: 0 };
    if (view === "records") {
      for (const [id, career] of careers) {
        record({ kind: "number_ones", id, value: career.number_ones, period: career.first_number_one ?? "" });
        record({ kind: "periods", id, value: career.periods, period: career.latest?.period ?? "" });
        record({ kind: "reentries", id, value: career.reentries, period: career.latest?.period ?? "" });
      }
      const records = ["number_ones", "reign", "periods", "run", "reentries", "climb", "fall", "debut"].flatMap(key =>
        (recordGroups.get(key) ?? []).sort((a, b) => a.period.localeCompare(b.period) || a.id - b.id));
      report.total = records.length;
      report.page = Math.min(page, Math.max(1, Math.ceil(report.total / limit)));
      report.records = records.slice((report.page - 1) * limit, report.page * limit);
    }
    if (view === "race") report.frames = frames;
    if ((view === "history" || view === "leaders") && report.first) {
      report.total = frames.length;
      report.page = Math.min(page, Math.max(1, Math.ceil(report.total / limit)));
      report.frames = frames.reverse().slice((report.page - 1) * limit, report.page * limit).reverse();
    }
    const displayed = new Set(report.frames.flatMap(frame => frame.rows.map(row => row.id)));
    const highlights = report.highlights;
    for (const row of [highlights?.leader, highlights?.climb, highlights?.fall, highlights?.debut, highlights?.return]) {
      if (row) displayed.add(row.id);
    }
    for (const row of report.records ?? []) displayed.add(row.id);
    for (const id of displayed) report.catalog[id] = catalog[id];
    return report;
  };
}
