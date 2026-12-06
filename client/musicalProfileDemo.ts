import type { Track } from "./api/api";
import { measure, type MusicalProfile, type ProfileCategory, type ProfileDimension, type ProfileSection, type ProfileWeight } from "./api/musicalProfile";

type Listen = { track: Track; time: string };
const sections = ["genres","moods","decades","tempo"] as const;
const names = ["Dream Pop","Jazz","Electronic","Post-Rock","Soul","Ambient","Indie Pop","House","Synthpop"];
const moods = ["Reflective","Energetic","Mellow","Hopeful","Restless","Warm"];
const years = [1978,1985,1994,2003,2015,2022];
const speedLabels = ["Under 80","80–99","100–119","120–139","140–159","160+"];
const zero = (): ProfileWeight => ({ plays:0, estimated_seconds:0 });
const add = (total: ProfileWeight, value: ProfileWeight, scale = 1) => {
  total.plays += value.plays * scale;
  total.estimated_seconds += value.estimated_seconds * scale;
};
const bump = (map: Map<string,ProfileWeight>, key: string, w: ProfileWeight, scale = 1) => {
  const current = map.get(key) ?? zero();
  add(current,w,scale);
  map.set(key,current);
};

function fixture(track: Track) {
  const id = track.id;
  const year = years[id % years.length];
  const bpm = 65 + id * 23 % 115;
  const band = [80,100,120,140,160].findIndex(upper=>bpm<upper);
  return { unmatched:id%13===0, year:id%7 ? year : 0, bpm:id%6 ? bpm : 0, tags:[
    id%11===0 ? ["Unknown"] : [names[id % names.length], ...(id%3===0 ? [names[(id+2)%names.length]] : [])],
    id%7===0 ? [] : id%10===0 ? ["Other"] : [moods[id%moods.length], ...(id%4===0 ? [moods[(id+3)%moods.length]] : [])],
    id%7 ? [`${Math.floor(year/10)*10}s`] : [], id%6 ? [speedLabels[band < 0 ? 5 : band]] : [],
  ] };
}

const valid = (date: string) => /^\d{4}-\d\d-\d\d$/.test(date) && Number.isFinite(Date.parse(date)) &&
  new Date(date).toISOString().slice(0,10) === date;
const localFormat = (timezone: string) => new Intl.DateTimeFormat("en-CA",{timeZone:timezone,year:"numeric",month:"2-digit",day:"2-digit"});
const monthIndex = (month: string) => Number(month.slice(0,4))*12+Number(month.slice(5,7))-1;
const monthLabel = (month: number) => `${String(Math.floor(month/12)).padStart(4,"0")}-${String(month%12+1).padStart(2,"0")}`;

export function buildDemoProfile(history: Listen[], params: URLSearchParams, duration: (track: Track)=>number, now = new Date()): MusicalProfile | null {
  let dates: Intl.DateTimeFormat;
  try { dates=localFormat(params.get("tz") || "UTC"); } catch { dates=localFormat("UTC"); }
  const timezone=dates.resolvedOptions().timeZone;
  const hours = new Intl.DateTimeFormat("en-GB",{timeZone:timezone,hour:"2-digit",hourCycle:"h23"});
  const today=dates.format(now);
  let start="", end=today;
  const range = params.get("range") || "all";
  if (range==="year") {
    const year=params.get("year");
    start=`${year}-01-01`; end=`${year}-12-31`;
  } else if (range==="month") {
    const prefix=params.get("month") || "";
    start=`${prefix}-01`;
    if (!valid(start)) return null;
    const next=monthLabel(monthIndex(prefix)+1);
    end=new Date(Date.parse(`${next}-01`)-86_400_000).toISOString().slice(0,10);
  } else if (range==="custom") {
    start=params.get("from") || "";
    end=params.get("to") || "";
  } else if (range!=="all") return null;
  if ((range!=="all" && !valid(start)) || !valid(end) || start>end || start>today) return null;
  if (end>today) end=today;
  const metric=params.get("rank_by") || "plays", credit=params.get("credit") || "fractional";
  if ((metric!=="plays" && metric!=="time") || (credit!=="fractional" && credit!=="full")) return null;
  const m=(w?:ProfileWeight)=>measure(metric,w);
  const totals=zero(), tracks=new Map<number,{track:Track;weight:ProfileWeight}>();
  const tagged=new Map<number, ReturnType<typeof fixture>>();
  const sumAge=zero(), knownAge=zero(), sumTempo=zero(), knownTempo=zero();
  const dims=sections.map(()=>({
    coverage:{covered:zero(),unknown:zero(),missing:zero(),uninformative:zero()},
    categories:new Map<string,ProfileCategory>(),
    parts:Array.from({length:4},()=>new Map<string,ProfileWeight>()),
    partWeights:Array.from({length:4},zero),
    months:new Map<number,Map<string,ProfileWeight>>(),
    monthWeights:new Map<number,ProfileWeight>(),
  }));
  const last=monthIndex(end.slice(0,7));
  for (const { track,time } of history) {
    const stamp=new Date(time);
    if (stamp>now) continue;
    const civil=dates.format(stamp);
    if (civil<start || civil>end) continue;
    const weight={plays:1,estimated_seconds:Math.max(0,duration(track))};
    add(totals,weight);
    const entry=tracks.get(track.id) ?? {track,weight:zero()};
    add(entry.weight,weight);
    tracks.set(track.id,entry);
    const tags=tagged.get(track.id) ?? fixture(track);
    tagged.set(track.id,tags);
    const year=Number(civil.slice(0,4));
    if (!tags.unmatched && tags.year && year>=tags.year) { add(knownAge,weight); add(sumAge,weight,year-tags.year); }
    if (!tags.unmatched && tags.bpm) { add(knownTempo,weight); add(sumTempo,weight,tags.bpm); }
    const hour=Number(hours.format(stamp));
    const part=hour>=5 && hour<12?0:hour>=12 && hour<17?1:hour>=17 && hour<22?2:3;
    const month=monthIndex(civil.slice(0,7));
    for (const [i,d] of dims.entries()) {
      const labels=tags.tags[i];
      const state=tags.unmatched?"unknown":!labels.length?"missing":["Unknown","Other"].includes(labels[0])?"uninformative":"covered";
      add(d.coverage[state],weight);
      if (state!=="covered") continue;
      if (i<2) {
        add(d.partWeights[part],weight);
        if (month>=last-119) {
          d.months.set(month,d.months.get(month) ?? new Map());
          const total=d.monthWeights.get(month) ?? zero();
          add(total,weight); d.monthWeights.set(month,total);
        }
      }
      for (const label of labels) {
        const key=label.toLowerCase();
        const row=d.categories.get(key) ?? {key,label,fractional:zero(),full:zero()};
        const share=1/labels.length;
        add(row.fractional,weight,share); add(row.full!,weight); d.categories.set(key,row);
        if (i<2) {
          bump(d.parts[part],key,weight,share);
          const monthly=d.months.get(month);
          if (monthly) bump(monthly,key,weight,share);
        }
      }
    }
  }
  const counts=(a:ProfileCategory,b:ProfileCategory)=>m(credit==="full"?b.full:b.fractional)-m(credit==="full"?a.full:a.fractional)||a.key.localeCompare(b.key);
  const catalog: MusicalProfile["track_catalog"]={};
  const selectedTracks: MusicalProfile["top_tracks"]=[];
  const artistCounts=new Map<number, MusicalProfile["top_artists"][number]>();
  const rank=(a: MusicalProfile["top_tracks"][number],b: MusicalProfile["top_tracks"][number])=>m(b)-m(a)||a.id-b.id;
  const result={} as Record<ProfileSection,ProfileDimension>;
  for (const [i,key] of sections.entries()) {
    const d=dims[i], categories=[...d.categories.values()].sort(counts);
    for (const {track,weight} of tracks.values()) {
      const tags=tagged.get(track.id)!;
      if (tags.unmatched || m(weight)<=0) continue;
      for (const label of tags.tags[i]) {
        const category=d.categories.get(label.toLowerCase());
        if (!category) continue;
        const prior=category.track_id ?? 0, leading=m(tracks.get(prior)?.weight);
        if (m(weight)>leading || (m(weight)===leading && track.id<prior)) category.track_id=track.id;
        if (params.get("section")===key && params.get("category")===category.key) {
          selectedTracks.push({id:track.id,name:track.title,image:track.image.large,...weight});
          for (const artist of track.artists) {
            const row=artistCounts.get(artist.id) ?? {id:artist.id,name:artist.name,image:"",...zero()};
            add(row,weight); artistCounts.set(artist.id,row);
          }
        }
      }
    }
    for (const category of categories) {
      const track=category.track_id && tracks.get(category.track_id)?.track;
      if (track) catalog[track.id]={name:track.title,image:track.image.large};
    }
    const squares=categories.reduce((sum,row)=>({plays:sum.plays+row.fractional.plays**2,
      estimated_seconds:sum.estimated_seconds+row.fractional.estimated_seconds**2}),zero());
    const first=start ? Math.max(last-119,monthIndex(start.slice(0,7))) : Math.min(last,...d.months.keys());
    result[key]={coverage:d.coverage,categories,category_count:categories.length,
      effective_categories:{plays:squares.plays?d.coverage.covered.plays**2/squares.plays:0,
        estimated_seconds:squares.estimated_seconds?d.coverage.covered.estimated_seconds**2/squares.estimated_seconds:0},
      months:d.months.size ? Array.from({length:last-first+1},(_,index)=>{
        const month=first+index; return {month:monthLabel(month),categories:Object.fromEntries(d.months.get(month) ?? []),
          covered:d.monthWeights.get(month) ?? zero()};
      }) : [],
      dayparts:i<2 ? ["morning","afternoon","evening","night"].map((key,p)=>({key,covered:d.partWeights[p],leaders:[...d.parts[p]]
        .map(([key,fractional])=>({key,label:d.categories.get(key)!.label,fractional}))
        .filter(row=>m(row.fractional)>0).sort((a,b)=>m(b.fractional)-m(a.fractional)||a.key.localeCompare(b.key)).slice(0,3)})) : [],
    };
  }
  const avg=(sum:ProfileWeight,known:ProfileWeight)=>({plays:known.plays?sum.plays/known.plays:null,
    time:known.estimated_seconds?sum.estimated_seconds/known.estimated_seconds:null});
  return {source_available:true,timezone,rank_by:metric,credit,totals,dimensions:result,track_catalog:catalog,
    release_age:avg(sumAge,knownAge),tempo:avg(sumTempo,knownTempo),top_tracks:selectedTracks.sort(rank).slice(0,5),
    top_artists:[...artistCounts.values()].sort(rank).slice(0,5)};
}
