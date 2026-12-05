import { describe, expect, it } from "vitest";
import { formatProblem, presetOf, videoCaps } from "./caps";

describe("videoCaps", () => {
  it("prefers hardware and reports it", () => {
    const c = videoCaps(["libx264", "h264_videotoolbox", "aac"]);
    expect(c).toMatchObject({ h264: true, hevc: false, vp9: false, aac: true, h264Encoder: "h264_videotoolbox", hardware: true });
  });
  it("detects a software-only LGPL build", () => {
    const c = videoCaps(["libopenh264", "aac", "libvpx-vp9"]);
    expect(c).toMatchObject({ h264Encoder: "libopenh264", hardware: false, vp9: true });
  });
  it("assumes everything for an unknown build", () => {
    expect(videoCaps(null).h264).toBe(true);
    expect(videoCaps([]).vp9).toBe(true);
  });
});

describe("formatProblem", () => {
  const lgpl = videoCaps(["aac"]);
  it("reports missing encoders", () => {
    expect(formatProblem(lgpl, "mp4", "h264", false)).toBe("noH264");
    expect(formatProblem(videoCaps(["libopenh264", "aac"]), "mp4", "hevc", false)).toBe("noHevc");
    expect(formatProblem(lgpl, "webm", "h264", false)).toBe("noVp9");
    expect(formatProblem(videoCaps(["libopenh264"]), "mkv", "h264", false)).toBe("noAac");
  });
  it("remux and gif need no encoder", () => {
    expect(formatProblem(videoCaps(["aac"]), "mkv", "h264", true)).toBe("");
    expect(formatProblem(videoCaps(["aac"]), "gif", "h264", false)).toBe("");
  });
});

describe("presetOf", () => {
  it("maps numbers to the nearest preset", () => {
    expect(presetOf(80)).toBe("high");
    expect(presetOf(70)).toBe("standard");
    expect(presetOf(10)).toBe("small");
  });
});
