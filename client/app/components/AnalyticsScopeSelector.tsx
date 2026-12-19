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
          {pathname === "/" ? "Applies to overview, activity, hourly listening, rankings and recent listens." : pathname === "/listens" ? "Applies to listening history." : entityDetail ? "Applies to personal detail statistics, activity, history and related rankings." : "This page uses instance-wide analytics."}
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
        <p className="text-(--color-fg-secondary)">Applies to the personal overview, hourly duration, detail totals and time rankings.</p>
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
