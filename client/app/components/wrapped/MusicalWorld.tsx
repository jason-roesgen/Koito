import { useState } from "react";
import { Activity, AudioLines, Disc3, Heart, Orbit } from "lucide-react";
import { Link } from "react-router";
import { measure, profileNumber, profileShare, type MusicalProfile, type ProfileSection } from "api/musicalProfile";
import { ProfileBars, ProfileTrend } from "../profile/ProfileCharts";
import type { ExportSelection } from "../../utils/wrappedExport";

export type ProfileChapter = "profile-genres" | "profile-evolution" | "profile-moods" | "profile-decades" | "profile-tempo" | "profile-world";
const sectionFor = {
  "profile-genres":"genres","profile-evolution":"genres","profile-moods":"moods","profile-decades":"decades","profile-tempo":"tempo",
} as const;
const worldLabels = { genres: "Genre", moods: "Mood", decades: "Era", tempo: "Tempo" } as const;
const worldIcons = { genres: Disc3, moods: Heart, decades: Orbit, tempo: AudioLines };
export const profileStoryReady = (data: MusicalProfile, key: ProfileSection) => {
  const coverage = data.dimensions[key].coverage.covered;
  const value = measure(data.rank_by,coverage), total = measure(data.rank_by,data.totals);
  return coverage.plays >= 5 && value > 0 && value >= total * .2;
};
export const profileWorldKeys = (data: MusicalProfile) =>
  (["genres","moods","decades","tempo"] as const).filter(key=>profileStoryReady(data,key));

export function profileChapterSelection(data: MusicalProfile, theme: ProfileChapter, selection: ExportSelection = {}) {
  const section = theme === "profile-world" ? (selection.profileSection ?? profileWorldKeys(data)[0]) : sectionFor[theme];
  const dimension = section && data.dimensions[section];
  if (!section || !dimension) return undefined;
  const rows = dimension.categories.filter(row=>measure(data.rank_by,row.fractional)>0).slice(0,5);
  const current = rows.find(row=>row.key===selection.profileCategory) ?? rows[0];
  const track = current?.track_id && data.track_catalog[current.track_id];
  return { section, dimension, rows, current, track: track && current?.track_id ? { ...track,id:current.track_id } : undefined };
}

export function WrappedProfileChapter({ data, theme, onSelect }: {
  data: MusicalProfile; theme: ProfileChapter; onSelect: (selection: ExportSelection)=>void;
}) {
  const [selection,setSelection] = useState<ExportSelection>({});
  const active = profileChapterSelection(data,theme,selection);
  if (!active) return null;
  const { section,dimension,rows,current,track } = active;
  const metric = data.rank_by;
  const covered = measure(metric,dimension.coverage.covered);
  const average = section === "decades" ? data.release_age[metric] : section === "tempo" ? data.tempo[metric] : null;
  const choose = (value: ExportSelection) => { setSelection(value); onSelect(value); };
  const coverage = profileShare(covered,measure(metric,data.totals));
  return <div className="wrapped-profile">
    {theme === "profile-world" ? <>
      <div className="wrapped-world-orbit" data-region={section}>
        {track?.image ? <img src={track.image} alt="" /> : <Orbit aria-hidden="true" />}
        <div><small>{worldLabels[section]}</small><strong>{current?.label}</strong></div>
      </div>
      <div className="wrapped-world" aria-label="Explore your musical world">
        {profileWorldKeys(data).map(key=>{
          const Icon=worldIcons[key], leader=data.dimensions[key].categories[0];
          return <button key={key} type="button" className="wrapped-action" aria-pressed={key===section}
            onClick={()=>choose({profileSection:key})}><Icon aria-hidden="true" /><span>{worldLabels[key]}</span><strong>{leader?.label}</strong></button>;
        })}
      </div>
      <p className="wrapped-caption">Each region is shaped by the tags on your recorded listens. Choose one to change the soundtrack selection.</p>
    </> : <>
      <div className="wrapped-profile-hero">
        {track?.image ? <img src={track.image} alt="" /> : <Activity aria-hidden="true" />}
        <div>{average != null ? <><strong>{profileNumber(average)}</strong><p>{section === "tempo" ? "Average BPM" : "Average music age in years"}</p></> :
          <><strong>{current?.label}</strong><p>{theme === "profile-evolution" ? "Monthly share" : "Leading tag in covered listening"}</p></>}</div>
      </div>
      {theme !== "profile-evolution" && <ProfileBars items={rows} covered={covered} metric={metric} />}
      {theme === "profile-evolution" && current && <ProfileTrend data={dimension} category={current.key} metric={metric} />}
      {rows.length > 1 && <label>{theme === "profile-evolution" ? "Genre trend" : "Explore a category"} <select value={current?.key}
        onChange={event=>choose({profileCategory:event.target.value})}>{rows.map(row=><option key={row.key} value={row.key}>{row.label}</option>)}</select></label>}
    </>}
    {track && <p><Link to={`/track/${track.id}`}>{track.name}</Link> <span className="wrapped-caption">· leading track in this category</span></p>}
    <p className="wrapped-caption">Usable {section} metadata covers {coverage} of {metric === "time" ? "estimated listening time" : "recorded plays"}.</p>
  </div>;
}

export function ProfileIdentityNotes({ data }: { data?: MusicalProfile }) {
  if (!data) return null;
  const keys = profileWorldKeys(data);
  if (!keys.length) return null;
  return <p className="wrapped-profile-note">
    {keys.slice(0,3).map(section=>`${worldLabels[section]}: ${data.dimensions[section].categories[0]?.label}`).join(" · ")}
    <small>Leaders within tagged listening</small>
  </p>;
}
