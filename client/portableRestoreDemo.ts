type State = "staged" | "analyzing" | "review" | "restoring" | "completed" | "cancelled";

export function syntheticPortableRestore() {
  const id = "synthetic-portable-restore";
  const digest = "0123456789abcdef".repeat(4);
  const total = 12000;
  let state: State = "staged";
  let began = 0;
  const update = () => {
    if ((state === "analyzing" || state === "restoring") && Date.now() - began >= 7000) {
      state = state === "analyzing" ? "review" : "completed";
    }
  };
  const job = () => {
    update();
    const active = state === "analyzing" || state === "restoring";
    return {
      id, sha256: digest, bytes: 5760000, state,
      events: active ? Math.floor(total * Math.min(1, (Date.now() - began) / 7000)) : total,
      stage: active ? (Date.now() - began < 2400 ? "validating" : "checking") : undefined,
      revision: state === "review" ? "fictional-review" : undefined,
      message: state === "cancelled" ? "Fictional restore cancelled." : "Synthetic example. Your listening history is untouched.",
      result: state === "review" || state === "completed" ? { inserted: 11920, replays: 80, rejected: 0, conflicts: 0 } : undefined,
    };
  };
  return function route(path: string, method: string | undefined, confirmation?: string) {
    update();
    if (path === "/" && method === "GET") return { status: 200, body: job() };
    if (path === "/" && method === "POST") return { status: 403, body: { error: "Use the staged fictional file in demo mode." } };
    if (path === "/" + id && method === "DELETE" && state !== "analyzing" && state !== "restoring") {
      state = "staged";
      return { status: 200, body: job() };
    }
    if (method === "POST" && path === "/" + id + "/analyze" && (state === "staged" || state === "review")) {
      state = "analyzing";
      began = Date.now();
      return { status: 202, body: job() };
    }
    if (method === "POST" && path === "/" + id + "/apply" && state === "review" && confirmation === "fictional-review") {
      state = "restoring";
      began = Date.now();
      return { status: 202, body: job() };
    }
    if (method === "POST" && path === "/" + id + "/cancel" && (state === "analyzing" || state === "restoring")) {
      state = "cancelled";
      return { status: 202, body: job() };
    }
    return { status: 409, body: { error: "Fictional restore job changed. Refresh its status." } };
  };
}
