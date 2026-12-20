import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { fetchAnalytics, type AnalyticsSource } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";
import { AudioLines, CalendarDays, Disc3, Heart, Waves } from "lucide-react";
import { Form, Link, useSearchParams } from "react-router";
import { measure, profileNumber, profileSections, profileShare, type MusicalProfile, type ProfileSection } from "api/musicalProfile";
import { ProfileBars, ProfileLeaders, ProfileTrend } from "../components/profile/ProfileCharts";

const icons = { genres: Disc3, moods: Heart, decades: CalendarDays, tempo: Waves };
const coverageLabels = { covered: "Usable", unknown: "Unmatched metadata", missing: "Missing field", uninformative: "Placeholder only" } as const;
const dayparts = { morning: "Morning · 05–11", afternoon: "Afternoon · 12–16", evening: "Evening · 17–21", night: "Night · 22–04" } as Record<string,string>;

function sectionFor(params: URLSearchParams): ProfileSection {
  const section = params.get("section");
  return section && Object.hasOwn(profileSections,section) ? section as ProfileSection : "genres";
}

function Filters({ params }: {params: URLSearchParams}) {
  const [range,setRange] = useState(params.get("range") || "all");
  const today = new Date();
  const date = today.toLocaleDateString("en-CA");
  return <Form className="profile-filters" method="get">
    <input type="hidden" name="section" value={sectionFor(params)} />
    <label>Period<select name="range" value={range} onChange={event=>setRange(event.target.value)}>
      <option value="all">All time</option><option value="year">Calendar year</option>
      <option value="month">Calendar month</option><option value="custom">Custom dates</option>
    </select></label>
    {range === "year" && <label>Year<input type="number" name="year" min={1} max={today.getFullYear()} required defaultValue={params.get("year") ?? today.getFullYear()} /></label>}
    {range === "month" && <label>Month<input type="month" name="month" required defaultValue={params.get("month") ?? date.slice(0,7)} /></label>}
    {range === "custom" && <>
      <label>From<input type="date" name="from" required defaultValue={params.get("from") ?? `${today.getFullYear()}-01-01`} /></label>
      <label>Through<input type="date" name="to" required defaultValue={params.get("to") ?? date} /></label>
    </>}
    <label>Rank by<select name="rank_by" defaultValue={params.get("rank_by") ?? "plays"}><option value="plays">Recorded plays</option><option value="time">Estimated listening time</option></select></label>
    <label>Attribution<select name="credit" defaultValue={params.get("credit") ?? "fractional"}><option value="fractional">Fractional credit</option><option value="full">Full-credit ranking</option></select></label>
    <button className="large-button">Apply filters</button>
  </Form>;
}

export default function MusicalProfile() {
  const { analytics } = useAppContext();
  const { current } = analytics;
  const [params] = useSearchParams();
  const section = sectionFor(params);
  const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  const { data: report, error, isPending } = useQuery({
    queryKey: ["analytics", "musical-profile", analytics.key, current.id, timezone, params.toString()],
    enabled: analytics.ready,
    queryFn: async ({ signal }) => {
      const filters = new URLSearchParams(params);
      filters.set("tz", timezone);
      filters.set("section", section);
      if (current.id !== "legacy") {
        return fetchAnalytics<MusicalProfile & { sources: AnalyticsSource[] }>("musical-profile", current, filters, signal);
      }
      const response = await fetch(`/apis/web/v1/musical-profile?${filters}`, { signal, cache: "no-store" });
      if (!response.ok) {
        const body = await response.json().catch(() => undefined);
        throw new Error(body?.error || "Couldn’t load Musical Profile.");
      }
      return await response.json() as MusicalProfile;
    },
  });
  const data = report?.dimensions[section];
  const metric = report?.rank_by ?? "plays";
  const selected = params.get("category") ?? "";
  const primary = data?.categories.find(row=>row.key===selected) ?? data?.categories[0];
  const eligible = data ? measure(metric,data.coverage.covered) : 0;
  const currentAverage = section === "decades" ? report?.release_age[metric] : section === "tempo" ? report?.tempo[metric] : null;
  const href = (key: ProfileSection, category?: string) => {
    const next = new URLSearchParams(params);
    next.set("section",key);
    if (category) next.set("category",category); else next.delete("category");
    return `?${next}`;
  };
  return <main className="musical-profile">
    <header className="profile-intro"><AudioLines aria-hidden="true" /><div><h1>Musical Profile</h1>
      <p>{current.label} · Recorded plays and estimated listening time</p></div></header>
    <Filters key={params.toString()} params={params} />
    <nav aria-label="Musical Profile sections" className="profile-tabs">
      {(Object.keys(profileSections) as ProfileSection[]).map(key=>{
        const Icon = icons[key];
        return <Link key={key} to={href(key)} aria-current={key===section ? "page" : undefined}><Icon size={17} aria-hidden="true" />{profileSections[key]}</Link>;
      })}
    </nav>
    {isPending && <p role="status" className="profile-panel">Loading Musical Profile…</p>}
    {error && <p role="alert" className="profile-panel">{error.message}</p>}
    {report && data && <>
      {!report.source_available && <p className="profile-panel">A Navidrome metadata sync is needed. An administrator can review the connection in Settings → Metadata.</p>}
      <section className="profile-panel">
        <h2>{profileSections[section]} coverage</h2>
        <p>Metadata coverage across selected listens · {report.timezone}</p>
        <div className="profile-table-scroll"><table><thead><tr><th scope="col">Metadata</th><th scope="col">Plays</th><th scope="col">Estimated time</th></tr></thead>
          <tbody>{(Object.keys(coverageLabels) as (keyof typeof coverageLabels)[]).map(key=><tr key={key}>
            <th scope="row">{coverageLabels[key]}</th>
            <td>{profileShare(data.coverage[key].plays, report.totals.plays)}</td>
            <td>{profileShare(data.coverage[key].estimated_seconds, report.totals.estimated_seconds)}</td>
          </tr>)}</tbody></table></div>
      </section>
      {report.totals.plays === 0 ? <p className="profile-panel">No recorded plays in this scope and period.</p> : eligible > 0 ? <>
        <section className="profile-panel">
          <h2>{profileSections[section]} distribution</h2>
          <p>Shares split credit across usable tags. {report.credit === "full" && "Rankings count each listen in full for every usable tag, so ranking credits can overlap."}</p>
          {currentAverage != null && <p className="profile-stat">{profileNumber(currentAverage)} <span>{section === "decades" ? "years · average music age at play" : "BPM · average tempo"}</span></p>}
          {(section === "genres" || section === "moods") && <p>{profileNumber(measure(metric,data.effective_categories))} effective categories across {data.category_count} tags</p>}
          <ProfileBars items={data.categories} covered={eligible} metric={metric} full={report.credit==="full"}
            selected={selected} categoryLink={section==="genres"||section==="moods" ? key=>href(section,key) : undefined} />
          {data.category_count > data.categories.length && <p>Showing the top {data.categories.length} of {data.category_count} categories.</p>}
        </section>
        {(section === "genres" || section === "moods") && primary && <>
          <section className="profile-panel"><h2>{primary.label} over time</h2>
            <p>Share of covered listening in each calendar month. Up to 120 months shown.</p>
            <ProfileTrend data={data} category={primary.key} metric={metric} />
            {selected ? <ProfileLeaders report={report} /> : <Link to={href(section,primary.key)}>See top songs and artists for {primary.label}</Link>}
          </section>
          <section className="profile-panel"><h2>Favorites by time of day</h2>
            <div className="profile-dayparts">{data.dayparts.map(part=><div key={part.key}>
              <h3>{dayparts[part.key]}</h3>
              {part.leaders.length ? <ProfileBars items={part.leaders} metric={metric} covered={measure(metric,part.covered)} categoryLink={key=>href(section,key)} /> : <p>No covered listening.</p>}
            </div>)}</div>
          </section>
        </>}
      </> : <p className="profile-panel">No usable {profileSections[section].toLowerCase()} metadata for this period and ranking metric.</p>}
    </>}
  </main>;
}
