import { useQuery } from "@tanstack/react-query";
import { fetchAnalytics, type AnalyticsEntityKind, type AnalyticsSource } from "api/analytics";
import { apiFetch } from "api/api";
import type { ArtistCertifications, CertificationMetric, TrackCertifications } from "api/certifications";
import { useAppContext } from "~/providers/AppProvider";

type Board = TrackCertifications | ArtistCertifications;

export function useCertificationBoard(kind: AnalyticsEntityKind, id: number, metric: CertificationMetric) {
  const { analytics } = useAppContext();
  const personal = analytics.current.id !== "legacy";
  const query = useQuery({
    queryKey: ["analytics", "certifications", analytics.key, analytics.current.id, kind, id, metric],
    enabled: analytics.ready && (kind !== "album" || personal),
    queryFn: ({ signal }) => personal
      ? fetchAnalytics<Board & { sources: AnalyticsSource[] }>(
        `certifications/${kind}/${id}`, analytics.current, new URLSearchParams({ metric }), signal)
      : apiFetch<Board>(`/apis/web/v1/${kind}/${id}/certifications`, { metric }, signal),
  });
  return { query, analytics };
}
