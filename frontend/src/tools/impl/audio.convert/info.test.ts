import { describe, expect, it } from "vitest";
import { audioFormatAvailable, codecName, describeMedia, fmtTime, parseTime } from "./info";
import type { Probe } from "../../toolkit/media";

const probe = (streams: Probe["streams"], seconds = 90): Probe => ({ format: "mp4", duration: 0 as never, seconds, bitrateKbps: 0, streams });

describe("describeMedia", () => {
  it("describes video and audio", () => {
    const p = probe([
      { index: 0, kind: "video", codec: "h264", width: 1920, height: 1080, fps: 29.97 },
      { index: 1, kind: "audio", codec: "aac", sampleRate: 48000, channels: "stereo" },
      { index: 2, kind: "audio", codec: "ac3" },
    ]);
    expect(describeMedia(p)).toBe("1920×1080 · H.264 · 29.97 fps · AAC 48 kHz stereo (+1) · 1:30");
  });
  it("ignores cover art and handles audio only", () => {
    const p = probe(
      [
        { index: 0, kind: "audio", codec: "mp3", sampleRate: 44100, channels: "stereo" },
        { index: 1, kind: "video", codec: "mjpeg", width: 500, height: 500, attachedPic: true },
      ],
      205,
    );
    expect(describeMedia(p)).toBe("MP3 44.1 kHz stereo · 3:25");
  });
  it("copes with no streams and unknown duration", () => {
    expect(describeMedia(probe(null, NaN))).toBe("");
  });
});

describe("helpers", () => {
  it("formats time", () => {
    expect(fmtTime(0)).toBe("0:00");
    expect(fmtTime(3725)).toBe("1:02:05");
    expect(fmtTime(-1)).toBe("");
  });
  it("names codecs", () => {
    expect(codecName("pcm_s16le")).toBe("PCM");
    expect(codecName("wmv3")).toBe("WMV3");
    expect(codecName("hevc")).toBe("HEVC");
  });
  it("parses times", () => {
    expect(parseTime("")).toBe(0);
    expect(parseTime("90")).toBe(90);
    expect(parseTime("1:30")).toBe(90);
    expect(parseTime("1:02:03.5")).toBe(3723.5);
    expect(parseTime("abc")).toBeNaN();
    expect(parseTime("1:2:3:4")).toBeNaN();
    expect(parseTime("-5")).toBeNaN();
  });
  it("checks encoder availability", () => {
    const lgpl = ["aac", "opus", "flac"];
    expect(audioFormatAvailable(lgpl, "mp3")).toBe(false);
    expect(audioFormatAvailable(lgpl, "aac")).toBe(true);
    expect(audioFormatAvailable(lgpl, "ogg")).toBe(true);
    expect(audioFormatAvailable(lgpl, "wav")).toBe(true);
    expect(audioFormatAvailable(null, "mp3")).toBe(true);
    expect(audioFormatAvailable([], "mp3")).toBe(true);
  });
});
