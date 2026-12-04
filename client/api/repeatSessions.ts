import type { ImageList, PaginatedResponse } from "./api";

export type RepeatSession = {
  track: {
    id: number;
    title: string;
    artists: { id: number; name: string }[];
    image: ImageList;
  };
  started_at: string;
  ended_at: string;
  play_count: number;
  estimated_seconds: number | null;
  elapsed_seconds: number;
};

export type RepeatSessionPage = PaginatedResponse<RepeatSession> & {
  minimum_plays: number;
  overview: {
    session_count: number;
    estimated_seconds: number;
    sessions_with_estimates: number;
    longest_session: RepeatSession | null;
  };
};

export type DailyLoop = {
  track: RepeatSession["track"];
  date: string;
  play_count: number;
  first_play: string;
  last_play: string;
  hours: number[];
};

export type DailyLoopPage = PaginatedResponse<DailyLoop> & {
  minimum_plays: number;
  timezone: string;
  overview: {
    total_loops: number;
    unique_songs: number;
    record: DailyLoop | null;
  };
};
