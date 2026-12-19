import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

export const hourLabel = (hour: number) => `${String(hour).padStart(2, "0")}:00`;

export default function HourlyListeningChart({ hours, unit }: {
  hours: { hour: number; value: number | null }[];
  unit: "minutes" | "plays";
}) {
  return (
    <div className="h-[240px] w-full min-w-0 sm:h-[280px]">
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={hours} margin={{ top: 10, right: 4, left: 0, bottom: 5 }} accessibilityLayer>
          <CartesianGrid vertical={false} stroke="var(--color-bg-tertiary)" />
          <XAxis dataKey="hour" ticks={[0, 4, 8, 12, 16, 20, 23]} tickFormatter={hourLabel} tick={{ fill: "var(--color-fg-secondary)", fontSize: 11 }} />
          <YAxis width={48} allowDecimals={unit === "minutes"} tick={{ fill: "var(--color-fg-secondary)", fontSize: 11 }} />
          <Tooltip
            labelFormatter={hour => `${hourLabel(Number(hour))}–${hourLabel((Number(hour) + 1) % 24)}`}
            formatter={value => [Number(value).toLocaleString(undefined, { maximumFractionDigits: 1 }), unit]}
            contentStyle={{ background: "var(--color-bg-secondary)", borderColor: "var(--color-bg-tertiary)", color: "var(--color-fg)" }}
            cursor={{ fill: "var(--color-bg-tertiary)" }}
          />
          <Bar dataKey="value" name={unit} fill="var(--color-primary)" radius={[3, 3, 0, 0]} isAnimationActive={false} />
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}
