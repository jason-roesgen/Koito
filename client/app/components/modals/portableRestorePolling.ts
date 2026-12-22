const retryDelays = [1000, 2000, 4000, 8000];

export function pollPortableRestore<Job extends { state: string }>(
  url: string,
  onStatus: (job: Job | null) => void,
  onError: (message: string, stopped: boolean) => void,
) {
  const controller = new AbortController();
  let timer: ReturnType<typeof setTimeout>;
  let failures = 0;

  const retry = () => {
    const delay = retryDelays[failures++];
    onError("Restore status is temporarily unavailable.", delay === undefined);
    if (delay !== undefined) timer = setTimeout(refresh, delay);
  };

  async function refresh() {
    try {
      const response = await fetch(url, { signal: controller.signal });
      if (controller.signal.aborted) return;
      if (!response.ok) {
        if (response.status >= 500 || response.status === 429) {
          retry();
        } else {
          onError(response.status === 401 || response.status === 403
            ? "Sign in to view restore status." : "Restore status is unavailable.", true);
        }
        return;
      }
      const job: Job | null = await response.json();
      if (controller.signal.aborted) return;
      failures = 0;
      onStatus(job);
      if (job?.state === "analyzing" || job?.state === "restoring") {
        timer = setTimeout(refresh, 2500);
      }
    } catch {
      if (!controller.signal.aborted) retry();
    }
  }

  void refresh();
  return () => {
    controller.abort();
    clearTimeout(timer);
  };
}
