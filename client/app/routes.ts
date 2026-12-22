import { type RouteConfig, index, route } from "@react-router/dev/routes";

export default [
  index("routes/Home.tsx"),
  route("/artist/:id", "routes/MediaItems/Artist.tsx"),
  route("/album/:id", "routes/MediaItems/Album.tsx"),
  route("/track/:id", "routes/MediaItems/Track.tsx"),
  route("/chart/top/albums", "routes/Charts/AlbumChart.tsx"),
  route("/chart/top/artists", "routes/Charts/ArtistChart.tsx"),
  route("/chart/top/tracks", "routes/Charts/TrackChart.tsx"),
  route("/listens", "routes/Charts/Listens.tsx"),
  route("/hall-of-fame", "routes/HallOfFame.tsx"),
  route("/listening-evolution", "routes/ListeningEvolution.tsx"),
  route("/charts", "routes/Charts/PersonalCharts.tsx"),
  route("/rewind", "routes/RewindPage.tsx"),
  route("/musical-profile", "routes/MusicalProfile.tsx"),
  route("/wrapped", "routes/WrappedPage.tsx"),
  route("/wrapped/studio", "routes/WrappedStudio.tsx"),
  ...(process.env.NODE_ENV === "development" ? [route("/wrapped/archive-preview", "routes/WrappedArchivePreview.tsx")] : []),
  route("/wrapped/playground", "routes/WrappedPlayground.tsx"),
  route("/theme-helper", "routes/ThemeHelper.tsx"),
] satisfies RouteConfig;
