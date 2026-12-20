export type WrappedPremiere = {
  year: number;
  server_time: string;
  unlock_at?: string;
  timezone?: string;
  locked: boolean;
  can_override: boolean;
};

const path = "/apis/web/v1/wrapped/premiere";

export async function fetchWrappedPremiere(signal: AbortSignal): Promise<WrappedPremiere> {
  const response = await fetch(path, { signal, cache: "no-store" });
  if (!response.ok) throw new Error("Couldn’t check the Wrapped premiere.");
  return await response.json() as WrappedPremiere;
}

export async function overrideWrappedPremiere(year: number): Promise<void> {
  const response = await fetch(path + "/override", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ year, confirm_spoilers: true }),
  });
  if (!response.ok) {
    const result = await response.json().catch(() => null);
    throw new Error(result?.error ?? "Couldn’t open Wrapped early.");
  }
}

export async function wrappedViewFailure(response: Response, message: string): Promise<never> {
  if (response.status === 423) throw new Response(await response.text(), {
    status: 423, headers: { "Content-Type": "application/json" },
  });
  throw new Response(message, { status: response.status });
}
