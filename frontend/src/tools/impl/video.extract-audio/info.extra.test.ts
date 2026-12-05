import { describe, expect, it } from "vitest";
import { audioTracks, trackChoices } from "./info";
import type { Probe } from "../../toolkit/media";

describe("audioTracks", () => {
  it("lists audio streams in order with 1-based labels", () => {
    const p = {
      format: "mkv",
      duration: 0 as never,
      seconds: 10,
      bitrateKbps: 0,
      streams: [
        { index: 0, kind: "video", codec: "h264" },
        { index: 1, kind: "audio", codec: "aac", channels: "stereo", sampleRate: 48000, language: "eng" },
        { index: 2, kind: "subtitle", codec: "subrip" },
        { index: 3, kind: "audio", codec: "ac3", channels: "5.1(side)", sampleRate: 44100 },
      ],
    } as Probe;
    expect(audioTracks(p)).toEqual([
      { ordinal: 0, label: "1 · AAC stereo 48 kHz · eng" },
      { ordinal: 1, label: "2 · AC-3 5.1(side) 44.1 kHz" },
    ]);
  });
  it("returns nothing for silent files", () => {
    expect(audioTracks({ format: "mp4", duration: 0 as never, seconds: 1, bitrateKbps: 0, streams: null })).toEqual([]);
  });
});

describe("trackChoices", () => {
  it("keeps only non-default choices for files still in the list", () => {
    expect(trackChoices({ "/a": 1, "/b": 0, "/gone": 2 }, ["/a", "/b"])).toEqual({ "/a": 1 });
  });
});
