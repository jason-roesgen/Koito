import type { Certification, CertificationMetric } from "./certifications";

export type TierTotals = Record<Certification["tier"], number>;
export type AchievementEvent = { track_id: number; award: Certification };
export type AchievementUpgrade = AchievementEvent & { from: Certification; elapsed_seconds: number };
export type AchievementProgress = { track_id: number; current: number; target: Omit<Certification, "reached_at">; ratio: number };
export type AchievementCatalog = Record<number, { name: string; image: string }>;
export type AchievementSummary = {
  methodology: "certification_analytics"; revision: number;
  earned: TierTotals; held_at_start: TierTotals;
  first?: AchievementEvent; highest_diamond?: AchievementEvent; gold_rush_month?: number;
  diamonds: AchievementEvent[];
  upgrades: Record<"platinum" | "diamond", AchievementUpgrade[]>;
  artists: { artist_id: number; songs: number; events: number }[];
  upcoming: AchievementProgress[]; road_to_diamond: AchievementProgress[];
  months: { month: number; counts: TierTotals; events: AchievementEvent[] }[];
  track_catalog: AchievementCatalog; artist_catalog: AchievementCatalog;
};
export type AchievementHistory = AchievementSummary & {
  metric: CertificationMetric; month: string; current_month: string; timezone: string; end_exclusive: string;
  timeline: AchievementEvent[]; page: number; items_per_page: number; has_next_page: boolean;
};

export const tiers = ["gold", "platinum", "diamond"] as const;
export const tierTotal = (counts: TierTotals) => counts.gold + counts.platinum + counts.diamond;
export const achievementKey = ({ track_id, award }: AchievementEvent) => `${track_id}:${award.plays}:${award.seconds ?? 0}`;
export function achievementMonth(month: number, monthStyle: "short" | "long" = "long") {
  return new Intl.DateTimeFormat(undefined, { month: monthStyle, timeZone: "UTC" }).format(new Date(Date.UTC(2024, month - 1, 1)));
}
export function achievementDate(timestamp: string, timezone: string) {
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: timezone }).format(new Date(timestamp));
}
export function achievementDuration(seconds: number) {
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor(seconds / 3600) % 24;
  const minutes = Math.floor(seconds / 60) % 60;
  return days ? `${days.toLocaleString()}d ${hours}h` : hours ? `${hours}h ${minutes}m` : minutes ? `${minutes}m` : `${seconds}s`;
}
export function achievementAmount(amount: number, metric: CertificationMetric) {
  if (metric === "plays") return `${amount.toLocaleString()} plays`;
  const minutes = Math.floor(amount / 60), seconds = amount % 60;
  return seconds ? `${minutes.toLocaleString()} min ${seconds}s` : `${minutes.toLocaleString()} min`;
}

export function achievementCards(data: AchievementSummary) {
  const cards: { event: AchievementEvent; story: string; elapsed?: number }[] = [];
  const add = (event: AchievementEvent | undefined, story: string, elapsed?: number) => {
    if (event && !cards.some(card => achievementKey(card.event) === achievementKey(event))) cards.push({ event, story, elapsed });
  };
  add(data.highest_diamond, "Highest Diamond");
  add(data.first, "First award");
  for (const [tier, story] of [["platinum", "Fastest Gold to Platinum"], ["diamond", "Fastest Platinum to Diamond"]] as const) {
    const upgrade = data.upgrades[tier][0];
    add(upgrade, story, upgrade?.elapsed_seconds);
  }
  return cards;
}
