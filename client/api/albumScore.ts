export type AlbumScore = {
  methodology: "album_score";
  revision: number;
  score: number;
  plays: number;
  edition_tracks: number;
  played_tracks: number;
  frequency: number;
  coverage: number;
  balance: number;
};

export type WrappedAlbumScores = {
  eligible_albums: number;
  top: (AlbumScore & { album_id: number; name: string; image: string })[];
};

export const albumScoreLabel = (score: number) =>
  `${score.toLocaleString(undefined, { maximumFractionDigits: 1 })} / 100`;
