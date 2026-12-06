import { gt, parse } from "semver";

const releasesURL = "https://github.com/jason-roesgen/Koito/releases";
const latestReleaseAPI = "https://api.github.com/repos/jason-roesgen/Koito/releases/latest";

export type KoitoUpdate = { version: string; url: string };

function appVersion(value: string) {
  // Existing JR images used the package tag as their application version.
  const version = value.replace(/^jr-(?=v)/, "");
  return version === version.trim() ? parse(version) : null;
}

export function stableUpdate(current: string, release: unknown): KoitoUpdate | null {
  const installed = appVersion(current);
  if (!installed || !release || typeof release !== "object") return null;
  const { tag_name: tag, draft, prerelease } = release as Record<string, unknown>;
  if (draft !== false || prerelease !== false || typeof tag !== "string" || !tag.startsWith("v")) return null;
  const available = appVersion(tag);
  if (!available || available.prerelease.length || !gt(available, installed)) return null;
  return { version: tag, url: `${releasesURL}/tag/${encodeURIComponent(tag)}` };
}

export async function checkKoitoUpdate(current: string, signal: AbortSignal, request = fetch) {
  if (!appVersion(current)) return null;
  try {
    const response = await request(latestReleaseAPI, {
      signal,
      headers: { Accept: "application/vnd.github+json" },
      credentials: "omit",
      redirect: "error",
    });
    return response.ok ? stableUpdate(current, await response.json()) : null;
  } catch {
    return null;
  }
}
