"""Create an optional Go build overlay that logs Spotify batch latencies."""

import argparse
import json
from pathlib import Path


def create_overlay(target):
    source = Path("internal/db/sqlite/spotify_execution.go").resolve()
    target = target.resolve()
    target.mkdir(parents=True, exist_ok=True)
    data = source.read_text().replace('"errors"', '"errors"\n\t"log"')
    call = "\t\tdone, err := s.commitSpotifyBatch(ctx, plan, lease)"
    if data.count(call) != 1:
        raise RuntimeError("The Spotify batch call moved; review the timing overlay for this revision.")
    timed = (
        "\t\tstarted := time.Now()\n"
        + call
        + '\n\t\tif err == nil { log.Printf("BENCHMARK_BATCH %d", time.Since(started).Nanoseconds()) }'
    )
    overlay_source = target / "timings.go"
    overlay_source.write_text(data.replace(call, timed))
    (target / "timings.json").write_text(json.dumps({"Replace": {str(source): str(overlay_source)}}))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("target", type=Path)
    create_overlay(parser.parse_args().target)
