import { useRef, useState, type ReactNode } from "react";
import { ArrowDownToLine, ArrowLeft, ArrowRight } from "lucide-react";
import { Form, Link, useLoaderData, useNavigation, type LoaderFunctionArgs } from "react-router";
import type { WrappedRanking, WrappedYear } from "api/wrapped";
import "./wrapped.css";

export async function clientLoader({ request }: LoaderFunctionArgs) {
  const params = new URL(request.url).searchParams;
  params.set("tz", Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC");
  const response = await fetch(`/apis/web/v1/wrapped?${params}`, { signal: request.signal });
  if (!response.ok) throw new Response("Couldn’t load this Wrapped year.", { status: response.status });
  const report: WrappedYear = await response.json();
  return report;
}

function durationLabel(seconds: number) {
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor(seconds / 60) % 60;
  return hours ? `${hours.toLocaleString()}h ${minutes}m` : minutes ? `${minutes}m` : `${seconds}s`;
}

function exportWrapped(data: WrappedYear) {
  const objectURL = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = objectURL;
  link.download = `koito-wrapped-${data.period.year}-${data.rank_by}.json`;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
}

function Art({ item }: { item: WrappedRanking }) {
  return item.image ? <img src={item.image} alt="" className="wrapped-art" /> :
    <div className="wrapped-art wrapped-art-empty" aria-hidden="true" />;
}

function WrappedSlide({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="wrapped-slide" aria-labelledby="wrapped-chapter-title">
      <h2 id="wrapped-chapter-title" className="wrapped-title">{title}</h2>
      {children}
    </section>
  );
}

function RankingSlide({ items, kind, byTime }: {
  items: WrappedRanking[]; kind: "track" | "artist" | "album"; byTime: boolean;
}) {
  const [first, ...rest] = items;
  const value = (item: WrappedRanking) =>
    byTime ? durationLabel(item.estimated_seconds) : `${item.plays.toLocaleString()} plays`;
  return (
    <div className="wrapped-rankings">
      <div className="wrapped-leader">
        <Art item={first} />
        <div>
          <Link to={`/${kind}/${first.id}`} className="wrapped-leader-name">{first.name}</Link>
          <p>{value(first)}{byTime ? " estimated" : ""}</p>
        </div>
      </div>
      {rest.length > 0 && (
        <ol start={2} className="wrapped-ranking-list">
          {rest.map(item => (
            <li key={item.id}>
              <Link to={`/${kind}/${item.id}`}>{item.name}</Link>
              <span>{value(item)}</span>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function Presentation({ data }: { data: WrappedYear }) {
  const [index, setIndex] = useState(0);
  const stage = useRef<HTMLDivElement>(null);
  const touchStart = useRef<{ x: number; y: number } | null>(null);
  const { totals, period } = data;
  const byTime = data.rank_by === "time";
  const slides: { name: string; title: string; content: ReactNode }[] = [
    { name: "Intro", title: `Your ${period.year} in music`, content: (
      <>
        <p className="wrapped-intro">{totals.plays ? "The songs, artists and albums that stayed with you." : "There are no recorded plays for this year."}</p>
        {totals.plays > 0 && <button className="wrapped-action wrapped-action-primary" onClick={() => {
          setIndex(1);
          stage.current?.focus();
        }}>Start listening back <ArrowRight size={17} /></button>}
      </>
    ) },
  ];
  if (totals.plays > 0) {
    slides.push({ name: "Totals", title: "Time well played", content: (
      <>
        <dl className="wrapped-totals">
          {[
            ["Estimated listening", totals.plays_with_known_duration ? durationLabel(totals.estimated_seconds) : "Unavailable"],
            ["Recorded plays", totals.plays.toLocaleString()],
            ["Active days", totals.active_days.toLocaleString()],
            ["Unique songs", totals.unique_tracks.toLocaleString()],
            ["Unique artists", totals.unique_artists.toLocaleString()],
            ["Unique albums", totals.unique_albums.toLocaleString()],
          ].map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
        </dl>
        <p className="wrapped-caption">Estimated from catalog durations for {totals.plays_with_known_duration.toLocaleString()} of {totals.plays.toLocaleString()} plays.</p>
      </>
    ) });
    for (const [kind, name, items] of [
      ["track", "Songs", data.top_tracks],
      ["artist", "Artists", data.top_artists],
      ["album", "Albums", data.top_albums],
    ] as const) {
      if (items.length) slides.push({ name, title: `Your top ${name.toLowerCase()}`, content: <RankingSlide items={items} kind={kind} byTime={byTime} /> });
    }
    if (byTime && !totals.plays_with_known_duration) {
      slides.push({ name: "Rankings", title: "Listening time unavailable", content: <p className="wrapped-intro">Switch to Plays to see your rankings for this year.</p> });
    }
    slides.push({ name: "Finale", title: "Until the next track", content: (
      <p className="wrapped-intro">{totals.active_days.toLocaleString()} days of music, saved in your listening history.</p>
    ) });
  }
  const current = slides[index];
  const move = (offset: number) => setIndex(value => Math.min(slides.length - 1, Math.max(0, value + offset)));

  return (
    <div className="wrapped-stage" ref={stage} tabIndex={0} role="group" aria-label="Wrapped presentation" onKeyDown={event => {
      if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
        event.preventDefault();
        move(event.key === "ArrowLeft" ? -1 : 1);
      }
    }}
      onTouchStart={event => {
        const finger = event.touches[0];
        touchStart.current = event.touches.length === 1 ? { x: finger.clientX, y: finger.clientY } : null;
      }}
      onTouchCancel={() => { touchStart.current = null; }}
      onTouchEnd={event => {
        const start = touchStart.current;
        touchStart.current = null;
        if (!start) return;
        const finger = event.changedTouches[0];
        const dx = finger.clientX - start.x, dy = finger.clientY - start.y;
        if (Math.abs(dx) > 60 && Math.abs(dx) > Math.abs(dy) * 1.5) move(dx < 0 ? 1 : -1);
      }}>
      <p className="wrapped-kicker" aria-live="polite" aria-atomic="true">{`${index + 1} of ${slides.length} · ${current.name}`}</p>
      <WrappedSlide key={current.name} title={current.title}>{current.content}</WrappedSlide>
      {slides.length > 1 && <nav aria-label="Wrapped chapters" className="wrapped-navigation">
        <button type="button" className="wrapped-action" aria-label="Previous chapter" disabled={index === 0} onClick={() => move(-1)}><ArrowLeft size={17} /><span>Previous</span></button>
        <div className="wrapped-chapter-list">
          {slides.map(({ name }, slide) =>
            <button type="button" key={name} onClick={() => setIndex(slide)} aria-current={index === slide ? "step" : undefined} aria-label={name} />,
          )}
        </div>
        <button type="button" className="wrapped-action" aria-label="Next chapter" disabled={index === slides.length - 1} onClick={() => move(1)}><span>Next</span><ArrowRight size={17} /></button>
      </nav>}
    </div>
  );
}

export default function WrappedPage() {
  const report = useLoaderData<typeof clientLoader>();
  const navigation = useNavigation();
  const { period } = report;
  return (
    <main className="wrapped-page">
      <header className="wrapped-header">
        <div>
          <h1 className="wrapped-brand">Koito Wrapped</h1>
          <p className="wrapped-caption">
            {period.calendar_year_complete ? "Full calendar year" : "Year in progress"} · {period.timezone} · {report.dataset === "synthetic" ? "Synthetic history" : "Recorded history"}
          </p>
        </div>
        <Form method="get" className="wrapped-controls" key={`${period.year}:${report.rank_by}`}>
          <label>Year <input name="year" type="number" min={1} max={period.current_year} required defaultValue={period.year} /></label>
          <label>Rank by <select name="rank_by" defaultValue={report.rank_by}><option value="plays">Plays</option><option value="time">Listening time</option></select></label>
          <button type="submit" className="wrapped-action" disabled={navigation.state !== "idle"}>Go</button>
        </Form>
      </header>
      <Presentation key={`${period.year}:${report.rank_by}`} data={report} />
      <div className="wrapped-footer">
        <p className="wrapped-caption">Totals reflect the listens recorded in Koito. Historical coverage can be incomplete.</p>
        <button type="button" className="wrapped-action" onClick={() => exportWrapped(report)}><ArrowDownToLine size={17} /> Download annual JSON</button>
      </div>
    </main>
  );
}
