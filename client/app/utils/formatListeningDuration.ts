export function formatListeningDuration(value: string | null): string {
  if (value === null) return "Unavailable";
  const ms = BigInt(value);
  const minutes = ms / 60_000n;
  const seconds = Number(ms % 60_000n) / 1000;
  if (minutes === 0n) return `${seconds.toLocaleString(undefined, { maximumFractionDigits: 3 })} s`;
  return `${minutes.toLocaleString()} min ${seconds.toLocaleString(undefined, { maximumFractionDigits: 3 })} s`;
}
