import { useState } from "react";
import { useLocation } from "react-router";
import { analyticsChoices, durationLabels, durationModes } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";

export default function AnalyticsScopeSelector() {
  const { analytics } = useAppContext();
  const { pathname } = useLocation();
  const [saved, setSaved] = useState<boolean | undefined>();
  const [savedDuration, setSavedDuration] = useState<boolean | undefined>();
  if (analytics.unavailable) return <p role="status" className="p-2 text-sm">Source selection is unavailable. Showing instance-wide history.</p>;
  if (!analytics.key || !analytics.ready) return null;
  const entityDetail = /^\/(track|album|artist)\/\d+\/?$/.test(pathname);
  const albumDetail = /^\/album\/\d+\/?$/.test(pathname);
  const fullRanking = /^\/chart\/top\/(tracks|albums|artists)\/?$/.test(pathname);
  const scopeDescription = pathname === "/" ? "Applies to overview, activity, hourly listening, rankings, recent listens and milestones."
    : pathname === "/listens" ? "Applies to listening history."
    : albumDetail ? "Applies to album statistics, certifications, chart history and Album Score."
    : entityDetail ? "Applies to personal detail statistics, activity, history and related rankings."
    : pathname === "/hall-of-fame" ? "Applies to certifications and monthly award history."
    : pathname === "/musical-profile" ? "Applies to the plays and estimated time used by Musical Profile."
    : import.meta.env.DEV && pathname === "/wrapped/archive-preview" ? "The archive preview has its own source and duration controls."
    : pathname.startsWith("/wrapped") ? "Wrapped Studio has its own report settings. Previews and saved editions retain their original scope."
    : pathname === "/charts" ? "Applies to standings, careers, Number Ones, records and races."
    : pathname === "/rewind" ? "Applies to personal Rewind totals, first-recorded counts and rankings."
    : pathname === "/listening-evolution" ? "Applies to Repeat Sessions and Daily Loops."
    : fullRanking ? "Applies to this catalog ranking."
    : "This page uses instance-wide analytics.";
  const nonDefault = analytics.current.id !== analytics.preferred.id;

  return (
    <div className="w-full border-b border-(--color-border) bg-secondary px-4 py-2 text-sm sm:px-8">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <label className="flex max-w-full flex-wrap items-center gap-2">
          <span>Analytics source</span>
          <select
            className="max-w-full rounded-(--border-radius) border border-(--color-border) bg-primary px-2 py-1.5"
            value={analytics.current.id}
            onChange={event => { analytics.select(event.target.value); setSaved(undefined); }}
          >
            {analyticsChoices.map(choice => <option key={choice.id} value={choice.id}>{choice.label}</option>)}
          </select>
        </label>
        {nonDefault && (
          <div className="flex flex-wrap gap-3">
            <button type="button" className="underline" onClick={() => setSaved(analytics.saveDefault())}>Save as default</button>
            <button type="button" className="underline" onClick={() => { analytics.select(analytics.preferred.id); setSaved(undefined); }}>Use default</button>
          </div>
        )}
        <p className="text-(--color-fg-secondary)">
          {scopeDescription}
        </p>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-2">
        <label className="flex items-center gap-2">
          <span>Listening duration</span>
          <select
            className="rounded-(--border-radius) border border-(--color-border) bg-primary px-2 py-1.5"
            value={analytics.duration}
            onChange={event => { analytics.selectDuration(event.target.value); setSavedDuration(undefined); }}
          >
            {durationModes.map(mode => <option key={mode} value={mode}>{durationLabels[mode]}</option>)}
          </select>
        </label>
        {analytics.duration !== analytics.preferredDuration && (
          <div className="flex flex-wrap gap-3">
            <button type="button" className="underline" onClick={() => setSavedDuration(analytics.saveDurationDefault())}>Save duration default</button>
            <button type="button" className="underline" onClick={() => { analytics.selectDuration(analytics.preferredDuration); setSavedDuration(undefined); }}>Use duration default</button>
          </div>
        )}
        <p className="text-(--color-fg-secondary)">{pathname === "/listening-evolution" ? "Repeat Session estimates use track durations in every mode." : pathname === "/hall-of-fame" ? "Listening-time awards always use catalog estimates." : pathname === "/musical-profile" ? "Musical Profile uses catalog estimates when ranking by listening time." : "Applies to personal duration totals, trends and time rankings."}</p>
      </div>
      {savedDuration !== undefined && (
        <p role="status">{savedDuration ? "Duration default saved for this browser." : "This browser could not save the duration default."}</p>
      )}
      {saved !== undefined && (
        <p role="status">{saved ? "Default saved for this browser." : "This browser could not save the default."}</p>
      )}
    </div>
  );
}
