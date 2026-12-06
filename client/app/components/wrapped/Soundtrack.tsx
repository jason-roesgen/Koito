import { useEffect, useRef, useState } from "react";
import { Pause, Play, Volume2, VolumeX } from "lucide-react";

export type SoundtrackTrack = { id: number; name: string };
export const soundtrackPath = "/apis/web/v1/wrapped/soundtrack";
type Status = "ready" | "loading" | "playing" | "paused" | "unavailable" | "ended";

export function useSoundtrackAvailability() {
  const [available, setAvailable] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    fetch(soundtrackPath, { signal: controller.signal }).then(response => {
      if (!controller.signal.aborted) setAvailable(response.status === 204);
    }).catch(() => {});
    return () => controller.abort();
  }, []);
  return available;
}

export function Soundtrack({ track, synthetic }: { track?: SoundtrackTrack; synthetic: boolean }) {
  const audio = useRef<HTMLAudioElement>(null);
  const loaded = useRef<SoundtrackTrack | undefined>(undefined);
  const intent = useRef(false);
  const animation = useRef(0);
  const [status, setStatus] = useState<Status>("ready");
  const [playing, setPlaying] = useState<SoundtrackTrack>();
  const [volume, setVolume] = useState(.45);
  const [muted, setMuted] = useState(false);
  const targetVolume = useRef(volume);

  function fade(to: number, done = () => {}) {
    cancelAnimationFrame(animation.current);
    const media = audio.current;
    if (!media) return;
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      media.volume = to;
      done();
      return;
    }
    const from = media.volume;
    const start = performance.now();
    const tick = (now: number) => {
      const t = Math.max(0, Math.min(1, (now - start) / 200));
      media.volume = from + (to - from) * t;
      if (t < 1) animation.current = requestAnimationFrame(tick);
      else done();
    };
    animation.current = requestAnimationFrame(tick);
  }

  function start(next: SoundtrackTrack, retry = false) {
    const media = audio.current;
    if (!media) return;
    if (retry || loaded.current?.id !== next.id) {
      media.pause();
      loaded.current = next;
      media.src = `${soundtrackPath}/${next.id}`;
    }
    media.volume = 0;
    setStatus("loading");
    media.play().catch(error => {
      if (!intent.current || loaded.current?.id !== next.id || error.name === "AbortError") return;
      if (error.name === "NotAllowedError") intent.current = false;
      setStatus(error.name === "NotAllowedError" ? "paused" : "unavailable");
    });
  }

  useEffect(() => {
    const media = audio.current;
    if (!media) return;
    return () => {
      cancelAnimationFrame(animation.current);
      media.pause();
      media.removeAttribute("src");
      media.load();
      intent.current = false;
      loaded.current = undefined;
    };
  }, []);

  useEffect(() => {
    const media = audio.current;
    if (!media || !intent.current) return;
    if (loaded.current?.id === track?.id) {
      if (!media.paused) fade(targetVolume.current);
      return;
    }
    const change = () => {
      if (track) start(track);
      else {
        loaded.current = undefined;
        media.pause();
        media.removeAttribute("src");
        media.load();
        setPlaying(undefined);
        setStatus("unavailable");
      }
    };
    if (media.paused) change();
    else fade(0, change);
    return () => cancelAnimationFrame(animation.current);
    // Source changes follow the Koito track ID and leave matching chapters uninterrupted.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [track?.id]);

  function toggle() {
    const media = audio.current;
    if (!media || !track) return;
    if (status === "playing" || status === "loading") {
      intent.current = false;
      cancelAnimationFrame(animation.current);
      media.pause();
      setStatus("paused");
      return;
    }
    intent.current = true;
    start(track, status === "unavailable");
  }

  const active = status === "playing" || status === "loading";
  return <div className="wrapped-soundtrack">
    <audio ref={audio} preload="none" loop={synthetic} muted={muted}
      onPlaying={() => {
        if (!intent.current || loaded.current?.id !== track?.id) return;
        setPlaying(loaded.current);
        setStatus("playing");
        fade(targetVolume.current);
      }}
      onEnded={() => setStatus("ended")}
      onError={() => { if (intent.current && loaded.current) setStatus("unavailable"); }} />
    <p aria-live="polite">
      <strong>{synthetic ? "Demo soundtrack" : "Soundtrack"}</strong>
      <span>{status === "playing" && playing ? `Playing ${playing.name}`
        : !track ? "No soundtrack for this chapter"
        : status === "unavailable" ? `${track.name} is unavailable`
        : status === "loading" ? `Loading ${track.name}`
        : status === "paused" ? `Paused · ${track.name}` : track.name}</span>
    </p>
    <button type="button" className="wrapped-action" disabled={!track} aria-label={active ? "Pause soundtrack" : "Play soundtrack"} onClick={toggle}>
      {active ? <Pause size={17} /> : <Play size={17} />}
    </button>
    <button type="button" className="wrapped-action" aria-label={muted ? "Unmute soundtrack" : "Mute soundtrack"} aria-pressed={muted} onClick={() => setMuted(value => !value)}>
      {muted ? <VolumeX size={17} /> : <Volume2 size={17} />}
    </button>
    <label>Volume<input type="range" min={0} max={1} step={.05} value={volume} onChange={event => {
      const value = Number(event.target.value);
      targetVolume.current = value;
      setVolume(value);
      if (status === "playing" && loaded.current?.id === track?.id) fade(value);
    }} /></label>
  </div>;
}
