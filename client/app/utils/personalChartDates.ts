import type { ChartPeriod } from "../../api/personalCharts";

const dayLabel = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });
const monthLabel = new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric", timeZone: "UTC" });

export const dateFromChartKey = (key: string) => new Date(`${key}T00:00:00Z`);
const keyOf = (date: Date) => date.toISOString().slice(0, 10);

export function chartStart(key: string, period: ChartPeriod) {
  const date = dateFromChartKey(key);
  if (!Number.isFinite(date.getTime()) || keyOf(date) !== key) return "";
  if (period === "yearly") date.setUTCMonth(0, 1);
  else if (period === "monthly") date.setUTCDate(1);
  else date.setUTCDate(date.getUTCDate() - (date.getUTCDay() + 6) % 7);
  return keyOf(date);
}

export function stepPersonalChart(key: string, period: ChartPeriod, offset: number) {
  const date = dateFromChartKey(key);
  if (period === "yearly") date.setUTCFullYear(date.getUTCFullYear() + offset);
  else if (period === "monthly") date.setUTCMonth(date.getUTCMonth() + offset);
  else date.setUTCDate(date.getUTCDate() + offset * 7);
  return keyOf(date);
}

export function chartPeriodLabel(key: string, period: ChartPeriod) {
  const date = dateFromChartKey(key);
  if (period === "yearly") return String(date.getUTCFullYear());
  if (period === "monthly") return monthLabel.format(date);
  const end = new Date(date);
  end.setUTCDate(end.getUTCDate() + 6);
  return dayLabel.formatRange(date, end);
}

export function formatChartCutoff(asOf: string, timezone: string, locales?: string) {
  const options = { dateStyle: "medium", timeStyle: "short" } as const;
  if (timezone !== "Local") {
    return new Intl.DateTimeFormat(locales, { ...options, timeZone: timezone }).format(new Date(asOf));
  }

  // Format the server's wall time without converting it to the browser's zone.
  const offset = asOf.match(/(Z|[+-]\d{2}:\d{2})$/)![0];
  const wallTime = new Date(asOf.slice(0, -offset.length) + "Z");
  const label = new Intl.DateTimeFormat(locales, { ...options, timeZone: "UTC" }).format(wallTime);
  return `${label} UTC${offset === "Z" ? "+00:00" : offset}`;
}
