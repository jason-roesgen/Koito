import "../../routes/musical-profile.css";
import type { CSSProperties } from "react";
import { Link } from "react-router";
import { measure, profileNumber, profileShare, type MusicalProfile, type ProfileCategory, type ProfileDimension, type ProfileMetric } from "api/musicalProfile";

export function ProfileBars({ items, metric, covered, full = false, selected, categoryLink }: {
  items: ProfileCategory[]; metric: ProfileMetric; covered: number; full?: boolean;
  selected?: string; categoryLink?: (key: string) => string;
}) {
  return <ol className="profile-bars">{items.filter(row => measure(metric,row.fractional) > 0).map(row => {
    const value = measure(metric,row.fractional);
    return <li key={row.key} data-selected={selected === row.key}>
      <div>{categoryLink ? <Link to={categoryLink(row.key)} aria-current={row.key === selected ? "true" : undefined}>{row.label}</Link> : <strong>{row.label}</strong>}
        <span>{full ? <>{profileNumber(measure(metric,row.full) / (metric === "time" ? 60 : 1))} {metric === "time" ? "min" : "plays"} · </> : null}{profileShare(value,covered)}</span></div>
      <i style={{ "--share": `${covered ? 100*value/covered : 0}%` } as CSSProperties} aria-hidden="true" />
    </li>;
  })}</ol>;
}

export function ProfileTrend({ data, category, metric }: { data: ProfileDimension; category: string; metric: ProfileMetric }) {
  if (!data.months.length) return <p>No monthly data in this period.</p>;
  return <div className="profile-trend-scroll" tabIndex={0} role="region" aria-label="Monthly share">
    <ol className="profile-trend" style={{ "--months": data.months.length } as CSSProperties}>
      {data.months.map(row => {
        const total = measure(metric,row.covered);
        const share = profileShare(measure(metric,row.categories[category]),total);
        const percent = total ? measure(metric,row.categories[category])/total*100 : 0;
        return <li key={row.month} title={`${row.month} · ${share}`}>
          <div aria-hidden="true"><i style={{height:`${percent}%`}} /></div>
          <span>{row.month}</span><strong>{share}</strong>
        </li>;
      })}
    </ol>
  </div>;
}

export function ProfileLeaders({ report }: { report: MusicalProfile }) {
  return <div className="profile-leaders">
    {([[report.top_tracks,"track","Top songs"],[report.top_artists,"artist","Top artists"]] as const).map(([rows,kind,title]) =>
      <div key={kind}><h3>{title}</h3>{rows.length ? <ol>{rows.map(row => <li key={row.id}>
        <Link to={`/${kind}/${row.id}`}>{row.name}</Link>
        <span>{profileNumber(measure(report.rank_by,row)/(report.rank_by === "time" ? 60 : 1))} {report.rank_by === "time" ? "min" : "plays"}</span>
      </li>)}</ol> : <p>No eligible listening in this category.</p>}</div>)}
  </div>;
}
