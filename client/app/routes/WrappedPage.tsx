import { WrappedPremiereScreen } from "~/components/wrapped/WrappedPremiere";
import { formatListeningDuration } from "~/utils/formatListeningDuration";
import { wrappedDurationCoverage, wrappedDurationLabel, wrappedSourceLabel, wrappedWholeMinutes } from "~/utils/wrappedMetric";
import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { ArrowDownToLine, ArrowLeft, ArrowRight, Maximize, Minimize, Music } from "lucide-react";
import { Form, Link, isRouteErrorResponse, useLoaderData, useNavigation, useRouteError, useSearchParams, type LoaderFunctionArgs } from "react-router";
import type { WrappedRanking, WrappedYear } from "api/wrapped";
import { albumScoreLabel, type WrappedAlbumScores } from "api/albumScore";
import { AlbumScoreBreakdown } from "../components/AlbumScore";
import { AwardHighlights, durationLabel, EvolutionHighlights, listeningMinutesLabel } from "../components/wrapped/Highlights";
import { ChartRace } from "../components/wrapped/ChartRace";
import { BookendSongs, SongReveal } from "../components/wrapped/SongReveal";
import { wrappedSongStories } from "../utils/wrappedStories";
import { ArtistCollection } from "../components/wrapped/ArtistCollection";
import { MusicalMemories, PastYou, TimeMachine } from "../components/wrapped/Memories";
import { Soundtrack, useSoundtrackAvailability, type SoundtrackTrack } from "../components/wrapped/Soundtrack";
import { WrappedExports } from "../components/wrapped/Exports";
import { awardTrack, type ExportSelection } from "../utils/wrappedExport";
import { ListeningPatterns, ListeningRhythm, MusicalIdentity } from "../components/wrapped/Identity";
import { AchievementStories } from "../components/wrapped/AchievementStories";
import { achievementCards } from "api/achievements";
import { downloadWrappedJSON, loadWrappedView, wrappedJSONName, wrappedViewQuery } from "api/wrappedArchive";
import "./wrapped.css";
import "./wrapped-stories.css";
import "./wrapped-memories.css";
import "./wrapped-media.css";
import "./wrapped-identity.css";
import "./wrapped-profile.css";
import "./wrapped-achievements.css";
import { profileChapterSelection, profileStoryReady, profileWorldKeys, WrappedProfileChapter, type ProfileChapter } from "../components/wrapped/MusicalWorld";

export async function clientLoader({ request }: LoaderFunctionArgs) {
  return loadWrappedView(request);
}

export function ErrorBoundary() {
  const error = useRouteError();
  if (isRouteErrorResponse(error) && error.status === 423 && error.data?.premiere) {
    return <main className="wrapped-page"><WrappedPremiereScreen premiere={error.data.premiere} standalone /></main>;
  }
  const message = isRouteErrorResponse(error) && typeof error.data === "string"
    ? error.data : "Couldn’t load Wrapped.";
  return <main className="wrapped-page space-y-3">
    <h1 className="wrapped-brand">Koito Wrapped</h1>
    <p role="alert">{message}</p>
    <Link className="wrapped-action" to="/wrapped/studio">Open Wrapped Studio</Link>
  </main>;
}

const formatNumber = (value: number) => value.toLocaleString();

function Count({ value, format = formatNumber }: { value: number; format?: (value: number) => string }) {
  const visual = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    const element = visual.current;
    if (!element) return;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)");
    let frame = 0;
    const finish = () => {
      cancelAnimationFrame(frame);
      element.textContent = format(value);
    };
    if (reduce.matches || value === 0) return;
    const start = performance.now();
    const update = (now: number) => {
      const elapsed = Math.min(1, (now - start) / 850);
      const progress = 1 - (1 - elapsed) ** 3;
      element.textContent = format(Math.round(value * progress));
      if (elapsed < 1) frame = requestAnimationFrame(update);
    };
    element.textContent = format(0);
    frame = requestAnimationFrame(update);
    reduce.addEventListener("change", finish);
    return () => {
      cancelAnimationFrame(frame);
      reduce.removeEventListener("change", finish);
    };
  }, [format, value]);
  return <><span className="wrapped-sr-only">{format(value)}</span><span aria-hidden="true" ref={visual}>{format(value)}</span></>;
}

function Art({ item }: { item: Pick<WrappedRanking, "image"> }) {
  return item.image ? <img src={item.image} alt="" className="wrapped-art" /> :
    <div className="wrapped-art wrapped-art-empty" aria-hidden="true"><Music /></div>;
}

function RankingSlide({ items, kind, byTime }: {
  items: WrappedRanking[]; kind: "track" | "artist" | "album"; byTime: boolean;
}) {
  const [first, ...rest] = items;
  const value = (item: WrappedRanking) =>
    byTime ? item.duration ? formatListeningDuration(item.duration.selected_ms) : durationLabel(item.estimated_seconds)
      : `${formatNumber(item.plays)} plays`;
  const method = byTime && first.duration ? wrappedDurationLabel(first.duration) : undefined;
  return (
    <div className="wrapped-rankings">
      <div className="wrapped-leader">
        <Art item={first} />
        <div className="wrapped-leader-copy">
          <Link to={`/${kind}/${first.id}`} className="wrapped-leader-name">{first.name}</Link>
          <p>{value(first)}{byTime && !method ? " estimated" : ""}</p>
          {method && <p className="wrapped-caption">{method} · {wrappedDurationCoverage(first.duration!)}</p>}
        </div>
      </div>
      {rest.length > 0 && (
        <ol start={2} className="wrapped-ranking-list">
          {rest.map((item, index) => (
            <li key={item.id} style={{ "--reveal": `${140 + index * 110}ms` } as CSSProperties}>
              <Link to={`/${kind}/${item.id}`}>{item.name}</Link>
              <span>{value(item)}{byTime && item.duration && <small className="block">{wrappedDurationCoverage(item.duration)}</small>}</span>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function AlbumScoresSlide({ scores, listened }: { scores: WrappedAlbumScores; listened: number }) {
  const [first, ...rest] = scores.top;
  return (
    <>
      <div className="wrapped-rankings">
        <div className="wrapped-leader">
          <Art item={first} />
          <div className="wrapped-leader-copy">
            <Link to={`/album/${first.album_id}`} className="wrapped-leader-name">{first.name}</Link>
            <p className="text-xl font-bold">{albumScoreLabel(first.score)}</p>
            <AlbumScoreBreakdown score={first} />
          </div>
        </div>
        {rest.length > 0 && <ol start={2} className="wrapped-ranking-list">
          {rest.map(item => <li key={item.album_id}><Link to={`/album/${item.album_id}`}>{item.name}</Link>
            <span>{albumScoreLabel(item.score)}</span></li>)}
        </ol>}
      </div>
      <p className="wrapped-caption">{formatNumber(scores.eligible_albums)} of {formatNumber(listened)} listened albums scored · Methodology revision {first.revision}</p>
    </>
  );
}

type ChapterActions = {
  soundtrackAvailable?: boolean;
  selectDetails: (details: ExportSelection) => void;
  chooseSoundtrack?: (track: SoundtrackTrack) => void;
  changeChapter: (index: number) => void;
};

export function createWrappedChapters(data: WrappedYear, stories: ReturnType<typeof wrappedSongStories>, {
  soundtrackAvailable, selectDetails, chooseSoundtrack, changeChapter,
}: ChapterActions = { selectDetails: () => {}, changeChapter: () => {} }) {
  const { totals, period } = data;
  const byTime = data.rank_by === "time";
  const slides: { theme: string; name: string; title?: string; content: ReactNode }[] = [
    { theme: "intro", name: "Intro", title: `Your ${period.year} in music`, content: (
      <>
        <div className="wrapped-orbit" aria-hidden="true"><Music /></div>
        <p className="wrapped-intro">{totals.plays ? "The songs, artists and albums that stayed with you." : "There are no recorded plays for this year."}</p>
        {(totals.plays > 0 || data.memories.years.length > 0) && <button className="wrapped-action wrapped-action-primary" onClick={() => {
          changeChapter(1);
        }}>{totals.plays > 0 ? "Start recap" : "Explore your timeline"} <ArrowRight size={17} /></button>}
      </>
    ) },
  ];
  if (totals.plays > 0) {
    slides.push({ theme: "totals", name: "Totals", title: "Time well played", content: (
      <>
        <div className="wrapped-total-hero">
          <strong>{data.duration ? wrappedWholeMinutes(data.duration.selected_ms) : totals.plays_with_known_duration ? <Count value={totals.estimated_seconds} format={listeningMinutesLabel} /> : "Unavailable"}</strong>
          <p>{data.duration ? wrappedDurationLabel(data.duration) : "Estimated listening time"}</p>
        </div>
        <dl className="wrapped-totals">
          {([
            ["Recorded plays", totals.plays], ["Active days", totals.active_days],
            ["Unique songs", totals.unique_tracks], ["Unique artists", totals.unique_artists], ["Unique albums", totals.unique_albums],
          ] as const).map(([label, value]) => <div key={label}><dt>{label}</dt><dd><Count value={value} /></dd></div>)}
        </dl>
        <p className="wrapped-caption">{data.duration ? wrappedDurationCoverage(data.duration)
          : `Estimated from catalog durations for ${formatNumber(totals.plays_with_known_duration)} of ${formatNumber(totals.plays)} plays.`}</p>
      </>
    ) });
    if (data.bookends.first) {
      slides.push({ theme: "bookends", name: "First and last", title: "Where it began and where it left off", content: <BookendSongs report={data} /> });
    }
    for (let i = data.top_tracks.length - 1; i >= 0; i--) {
      const track = data.top_tracks[i];
      slides.push({ theme: `song-${i + 1}`, name: `Song #${i + 1}`,
        content: <SongReveal track={track} rank={i + 1} story={stories.get(track.id)!} report={data} /> });
    }
    for (const [kind, name, items] of [
      ["track", "Songs", data.top_tracks],
      ["artist", "Artists", data.top_artists],
      ["album", "Albums", data.top_albums],
    ] as const) {
      if (items.length) slides.push({ theme: kind, name, title: `Your top ${name.toLowerCase()}`, content: <RankingSlide items={items} kind={kind} byTime={byTime} /> });
    }
    if (data.album_scores?.top.length) {
      slides.push({ theme: "album-score", name: "Album Score", title: "The albums you explored", content:
        <AlbumScoresSlide scores={data.album_scores} listened={totals.unique_albums} /> });
    }
    if (data.memories.artist_cards.length) {
      slides.push({ theme: "artist-collection", name: "Artist collection", title: "Your artist collection",
        content: <ArtistCollection report={data} onSelect={selectDetails} /> });
    }
    if (byTime && (data.duration ? data.duration.selected_ms === null : !totals.plays_with_known_duration)) {
      slides.push({ theme: "track", name: "Rankings", title: "Listening time unavailable", content: <p className="wrapped-intro">Choose Plays in Studio to see your rankings for this year.</p> });
    }
    slides.push(
      { theme: "chart-race", name: "Chart race", title: "The year in charts", content: <ChartRace report={data} onSelect={selectDetails} /> },
      { theme: "evolution", name: "Evolution", title: "On repeat", content: <EvolutionHighlights evolution={data.listening_evolution} timezone={period.timezone} onSoundtrack={soundtrackAvailable ? chooseSoundtrack : undefined} /> },
      { theme: "awards", name: "Awards", title: "A year of awards", content: <AwardHighlights awards={data.certifications} timezone={period.timezone} onSelect={selectDetails} /> },
      { theme: "speed", name: "Fastest awards", title: "Fastest to certify", content: <AwardHighlights awards={data.certifications} timezone={period.timezone} fastest onSelect={selectDetails} /> },
      { theme: "memories", name: "Musical memories", title: "What stayed with you",
        content: <MusicalMemories report={data} onSelect={selectDetails} /> },
      { theme: "time-machine", name: "Time Machine", title: "Your listening time machine",
        content: <TimeMachine report={data} onSelect={selectDetails} /> },
      { theme: "past-you", name: "Past You", title: "You, a year apart",
        content: <PastYou report={data} /> },
      { theme: "identity", name: "Musical identity", title: "The shape of your listening", content: <MusicalIdentity report={data} /> },
      { theme: "rhythm", name: "Listening rhythm", title: "When music found you", content: <ListeningRhythm report={data} onSelect={selectDetails} /> },
      { theme: "patterns", name: "Listening patterns", title: "The songs you kept coming back to",
        content: <ListeningPatterns report={data} onSelect={selectDetails} onSoundtrack={soundtrackAvailable ? chooseSoundtrack : undefined} /> },
    );
    const profile = data.musical_profile;
    if (Object.values(data.certifications).some(awards => awards.achievements)) {
      slides.push({ theme: "achievement-timeline", name: "Certification timeline", title: "The year in milestones",
        content: <AchievementStories report={data} theme="achievement-timeline" onSelect={selectDetails} /> });
      if (Object.values(data.certifications).some(awards => awards.achievements?.first)) {
        slides.push({ theme: "achievement-collectible", name: "Award collection", title: "A collection of firsts and records",
          content: <AchievementStories report={data} theme="achievement-collectible" onSelect={selectDetails} /> });
      }
      slides.push({ theme: "award-progress", name: "Road to Diamond", title: "Your next milestone",
        content: <AchievementStories report={data} theme="award-progress" onSelect={selectDetails} /> });
    }
    if (profile) {
      const chapter = (theme: ProfileChapter, name: string, title: string) => ({
        theme,name,title,content:<WrappedProfileChapter data={profile} theme={theme} onSelect={selectDetails} />,
      });
      if (profileStoryReady(profile,"genres")) {
        slides.push(chapter("profile-genres","Top genres","The sounds you came back to"),
          chapter("profile-evolution","Genre evolution","Changing frequencies"));
      }
      if (profileStoryReady(profile,"moods")) slides.push(chapter("profile-moods","Favorite moods","The moods in your rotation"));
      if (profileStoryReady(profile,"decades")) slides.push(chapter("profile-decades","Musical decades","Across the decades"));
      if (profileStoryReady(profile,"tempo")) slides.push(chapter("profile-tempo","Tempo profile","Find your pace"));
      if (profileWorldKeys(profile).length) slides.push(chapter("profile-world","Musical world","Your Musical World"));
    }
    slides.push(
      { theme: "finale", name: "Finale", title: "Until the next track", content: (
        <div className="wrapped-finale">
          <strong><Count value={totals.active_days} /></strong>
          <p>Days with music in your listening history</p>
          <button type="button" className="wrapped-action" onClick={() => {
            changeChapter(0);
            }}>Replay recap</button>
        </div>
      ) },
    );
  }
  if (!totals.plays && data.memories.years.length > 0) {
    slides.push({ theme: "time-machine", name: "Time Machine", title: "Your listening time machine",
      content: <TimeMachine report={data} onSelect={selectDetails} /> });
  }
  return slides;
}

function Presentation({ data, initialChapter }: { data: WrappedYear; initialChapter?: string }) {
  const [index, setIndex] = useState<number>();
  const [immersive, setImmersive] = useState(false);
  const [backward, setBackward] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const presentationButton = useRef<HTMLButtonElement>(null);
  const touchStart = useRef<{ x: number; y: number } | null>(null);
  const stories = useMemo(() => wrappedSongStories(data), [data]);
  const [selection, setSelection] = useState<ExportSelection>({});
  const [chosenSoundtrack, chooseSoundtrack] = useState<SoundtrackTrack>();
  const soundtrackAvailable = useSoundtrackAvailability();
  const selectDetails = useCallback((details: ExportSelection) => {
    setSelection(previous => ({ ...previous, ...details }));
    if (details.identityPattern !== undefined) chooseSoundtrack(undefined);
  }, []);

  function changeChapter(next: number) {
    if (next === active) return;
    setSelection({});
    chooseSoundtrack(undefined);
    setBackward(next < active);
    setIndex(next);
  }
  function togglePresentation() {
    const surface = dialog.current;
    if (!surface) return;
    surface.close();
    if (immersive) surface.show();
    else surface.showModal();
    setImmersive(!immersive);
    presentationButton.current?.focus();
  }

  const slides = createWrappedChapters(data, stories, {
    soundtrackAvailable, selectDetails, chooseSoundtrack, changeChapter: next => {
      changeChapter(next);
      stage.current?.focus();
    },
  });
  const initial = Math.max(0, slides.findIndex(slide => slide.theme === initialChapter));
  const active = Math.min(index ?? initial, slides.length - 1);
  const current = slides[active];
  const soundtrack = chapterSoundtrack(data, current.theme, selection, chosenSoundtrack);
  const move = (offset: number) => changeChapter(Math.min(slides.length - 1, Math.max(0, active + offset)));

  useEffect(() => {
    const surface = dialog.current;
    if (!surface) return;
    if (surface.matches(":modal")) surface.scrollTop = 0;
    else if (surface.getBoundingClientRect().top < 0) surface.scrollIntoView({ block: "start" });
  }, [current.name]);

  return (
    <dialog open className="wrapped-dialog" ref={dialog} aria-labelledby="wrapped-chapter-title"
      onCancel={event => {
        event.preventDefault();
        if (immersive) togglePresentation();
      }}>
      <div className="wrapped-stage" ref={stage} tabIndex={0} role="group" aria-label="Wrapped presentation"
        data-theme={current.theme} data-backward={backward} onKeyDown={event => {
          if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
          if (event.target instanceof HTMLSelectElement || event.target instanceof HTMLInputElement) return;
          if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
            event.preventDefault();
            move(event.key === "ArrowLeft" ? -1 : 1);
          }
        }}
        onTouchStart={event => {
          const finger = event.touches[0];
          const interactive = event.target instanceof Element && event.target.closest("input, select, button, summary");
          touchStart.current = !interactive && event.touches.length === 1 ? { x: finger.clientX, y: finger.clientY } : null;
        }}
        onTouchCancel={() => { touchStart.current = null; }}
        onTouchEnd={event => {
          const start = touchStart.current;
          touchStart.current = null;
          const finger = event.changedTouches[0];
          if (!start || !finger) return;
          const dx = finger.clientX - start.x, dy = finger.clientY - start.y;
          if (Math.abs(dx) > 60 && Math.abs(dx) > Math.abs(dy) * 1.5) move(dx < 0 ? 1 : -1);
        }}>
        <div className="wrapped-stage-header">
          <p className="wrapped-kicker" aria-live="polite" aria-atomic="true">{`${active + 1} of ${slides.length} · ${current.name}`}</p>
          <div className="wrapped-stage-actions">
            <WrappedExports report={data} chapters={slides} current={current} stories={stories} selection={selection} />
            <button type="button" className="wrapped-action" ref={presentationButton} onClick={togglePresentation}>
              {immersive ? <Minimize size={17} /> : <Maximize size={17} />}
              {immersive ? "Exit presentation" : "Presentation"}
            </button>
          </div>
        </div>
        {data.generation && <p className="wrapped-caption">{wrappedSourceLabel(data.sources ?? [])} · {data.period.year}{data.duration && ` · ${wrappedDurationLabel(data.duration)}`}</p>}
        {soundtrackAvailable && <Soundtrack track={soundtrack} synthetic={data.dataset === "synthetic"} />}
        <section key={current.name} className="wrapped-slide" aria-labelledby="wrapped-chapter-title">
          {current.title && <h2 id="wrapped-chapter-title" className="wrapped-title">{current.title}</h2>}
          {current.content}
        </section>
        {slides.length > 1 && <nav aria-label="Wrapped chapters" className="wrapped-navigation">
          <button type="button" className="wrapped-action" aria-label="Previous chapter" disabled={active === 0} onClick={() => move(-1)}><ArrowLeft size={17} /><span>Previous</span></button>
          <div className="wrapped-chapter-list">
            {slides.map(({ name }, slide) =>
              <button type="button" key={name} onClick={() => changeChapter(slide)} aria-current={active === slide ? "step" : undefined} aria-label={name} />,
            )}
          </div>
          <button type="button" className="wrapped-action" aria-label="Next chapter" disabled={active === slides.length - 1} onClick={() => move(1)}><span>Next</span><ArrowRight size={17} /></button>
        </nav>}
      </div>
    </dialog>
  );
}

function chapterSoundtrack(data: WrappedYear, theme: string, selection: ExportSelection, chosen?: SoundtrackTrack): SoundtrackTrack | undefined {
  const track = (id?: number, catalog = data.historical_charts.track_catalog) => id && catalog[id] ? { id, name: catalog[id].name } : undefined;
  if (theme.startsWith("song-")) return data.top_tracks[Number(theme.slice(5)) - 1];
  if (theme.startsWith("profile-") && data.musical_profile) {
    return profileChapterSelection(data.musical_profile,theme as ProfileChapter,selection)?.track;
  }
  switch (theme) {
    case "achievement-timeline":
    case "achievement-collectible":
    case "award-progress": {
      const awards = data.certifications[selection.metric ?? "plays"].achievements;
      if (!awards) return undefined;
      const id = theme === "achievement-timeline" ? selection.achievementTrack ??
        awards.months[(selection.achievementMonth ?? awards.gold_rush_month ?? 1) - 1]?.events[0]?.track_id
        : theme === "achievement-collectible" ? achievementCards(awards)[selection.achievementCard ?? 0]?.event.track_id
          : (awards.road_to_diamond[0] ?? awards.upcoming[0])?.track_id;
      return track(id, awards.track_catalog);
    }
    case "artist":
    case "artist-collection": {
      const cards = data.memories.artist_cards;
      const card = theme === "artist" ? cards[0] : cards.find(card => card.artist_id === selection.artistID) ?? cards.at(-1);
      return track(card?.favorite_track?.id, data.memories.track_catalog);
    }
    case "time-machine": {
      const years = data.memories.years;
      const year = years.find(year => year.year === (selection.year ?? data.period.year)) ?? years.at(-1);
      return track(year?.top_track?.id, data.memories.track_catalog);
    }
    case "bookends":
      return track(data.bookends.first?.track_id);
    case "evolution": {
      const record = data.listening_evolution.repeat_overview.longest_session ?? data.listening_evolution.daily_overview.record;
      return chosen ?? (record ? { id: record.track.id, name: record.track.title } : undefined);
    }
    case "awards":
    case "speed":
      return awardTrack(data, selection.metric ?? "plays", theme === "speed" ? selection.tier ?? "gold" : undefined);
    case "chart-race": {
      const frames = data.historical_charts[selection.chartFrequency ?? "monthly"].periods;
      return track((frames.find(frame => frame.start === selection.chartStart) ?? frames[0])?.tracks[0]?.id);
    }
    case "rhythm": {
      const identity = data.musical_identity;
      return track(identity.dayparts[selection.identityPart ?? 0]?.top_track?.id, identity.track_catalog);
    }
    case "patterns": {
      const identity = data.musical_identity;
      const id = [identity.obsessions[0]?.track_id, identity.most_days[0]?.id,
        identity.emerging[0]?.id, identity.rediscovery_candidates[0]?.id][selection.identityPattern ?? 0];
      return chosen ?? track(id, identity.track_catalog);
    }
    case "memories":
      return track((data.memories.rediscovered[0] ?? data.memories.first_recorded_tracks[0])?.id, data.memories.track_catalog);
    default:
      return data.top_tracks[0];
  }
}

export default function WrappedPage() {
  const { report, edition, preview } = useLoaderData<typeof clientLoader>();
  const navigation = useNavigation();
  const [params] = useSearchParams();
  const { period } = report;
  const chapter = params.get("chapter") ?? undefined;
  return (
    <main className="wrapped-page">
      <header className="wrapped-header">
        <div>
          <h1 className="wrapped-brand">Koito Wrapped</h1>
          <p className="wrapped-caption">
            {edition ? `Saved edition · ${edition.name}` : preview ? "Reviewed personal preview" : period.calendar_year_complete ? "Live recap" : "Live preview"}
            {" · "}{period.calendar_year_complete ? "Full calendar year" : "Year in progress"} · {period.timezone} · {report.dataset === "synthetic" ? "Synthetic history" : "Recorded history"}
          </p>
        </div>
        {report.generation ? <p className="wrapped-caption">Cutoff {new Intl.DateTimeFormat(undefined, {
          dateStyle: "medium", timeStyle: "medium", timeZone: period.timezone,
        }).format(new Date(report.generation.cutoff_exclusive))} (exclusive)</p> :
        edition ? <Link className="wrapped-action" to={`/wrapped${wrappedViewQuery(report)}`}>Open live recap</Link> :
        <Form method="get" className="wrapped-controls" key={`${period.year}:${report.rank_by}`}>
          <label>Year <input name="year" type="number" min={1} max={period.current_year} required defaultValue={period.year} /></label>
          <label>Rank by <select name="rank_by" defaultValue={report.rank_by}><option value="plays">Plays</option><option value="time">Listening time</option></select></label>
          <button type="submit" className="wrapped-action" disabled={navigation.state !== "idle"}>Go</button>
        </Form>}
        <Link className="wrapped-action" to={`/wrapped/studio${wrappedViewQuery(report, edition, undefined, preview)}`}>Wrapped Studio</Link>
      </header>
      <Presentation key={`${edition?.id ?? preview?.reference ?? period.year}:${report.rank_by}:${chapter ?? ""}`} data={report} initialChapter={chapter} />
      <div className="wrapped-footer">
        <p className="wrapped-caption">{report.generation
          ? "Historical charts and song timelines use catalog estimates for time. Certifications, Musical Profile and Album Score keep their own rules."
          : "Totals reflect the listens recorded in Koito. Historical coverage can be incomplete."}</p>
        <button type="button" className="wrapped-action" onClick={() => downloadWrappedJSON(report, wrappedJSONName(report, edition))}><ArrowDownToLine size={17} /> Download annual JSON</button>
      </div>
    </main>
  );
}
