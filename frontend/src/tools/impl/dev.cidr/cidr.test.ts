import { describe, it, expect } from "vitest";
import { parseCidr, ipv4Number, ipv4, maskPrefix, splitNetwork, compareNetwork, subnetCsv } from "./cidr";
describe("IPv4 CIDR", () => {
  it("normalizes host bits and calculates complete address ranges", () => {
    const n = parseCidr("192.168.10.25/24");
    expect(n.cidr).toBe("192.168.10.0/24");
    expect(n.normalized).toBe(true);
    expect(ipv4(n.mask)).toBe("255.255.255.0");
    expect(ipv4(n.wildcard)).toBe("0.0.0.255");
    expect(n.usable).toBe(254);
    expect(ipv4(n.first)).toBe("192.168.10.1");
    expect(ipv4(n.last)).toBe("192.168.10.254");
  });
  it("accepts contiguous masks including /0 and /32", () => {
    expect(parseCidr("10.0.0.1/255.255.0.0").prefix).toBe(16);
    expect(maskPrefix("0.0.0.0")).toBe(0);
    expect(maskPrefix("255.255.255.255")).toBe(32);
    expect(parseCidr("255.255.255.255/0").total).toBe(4294967296);
    expect(parseCidr("0.0.0.0/0").usable).toBe(4294967294);
  });
  it("treats /31 as a point-to-point range and /32 as one host", () => {
    const a = parseCidr("10.0.0.0/31");
    expect(a.usable).toBe(2);
    expect(ipv4(a.first)).toBe("10.0.0.0");
    expect(ipv4(a.last)).toBe("10.0.0.1");
    const b = parseCidr("255.255.255.255/32");
    expect(b.usable).toBe(1);
    expect(ipv4(b.last)).toBe("255.255.255.255");
  });
  it("rejects ambiguous or invalid addresses and noncontiguous masks", () => {
    for (const s of [
      "256.1.1.1/24",
      "01.2.3.4/24",
      "::1/24",
      "1.2.3/24",
      "1.2.3.4/33",
      "1.2.3.4/-1",
      "1.2.3.4/255.0.255.0",
      "1.2.3.4/24/2",
    ])
      expect(() => parseCidr(s)).toThrow();
  });
  it("splits without allocating a huge subnet list", () => {
    const s = splitNetwork(parseCidr("0.0.0.0/0"), 32);
    expect(s.total).toBe(4294967296);
    expect(s.rows).toHaveLength(256);
    expect(s.rows[255]!.cidr).toBe("0.0.0.255/32");
    expect(splitNetwork(parseCidr("192.168.0.0/24"), 26).rows.map((n) => n.cidr)).toEqual([
      "192.168.0.0/26",
      "192.168.0.64/26",
      "192.168.0.128/26",
      "192.168.0.192/26",
    ]);
    expect(() => splitNetwork(parseCidr("10.0.0.0/24"), 23)).toThrow("subnet");
  });
  it("compares ranges and exports only provided rows", () => {
    const n = parseCidr("10.1.0.0/16");
    expect(compareNetwork(n, "10.1.4.5").relation).toBe("inside");
    expect(compareNetwork(n, "10.0.0.0/8").relation).toBe("contains");
    expect(compareNetwork(n, "10.2.0.0/16").relation).toBe("outside");
    expect(compareNetwork(n, "10.1.2.3/16").relation).toBe("equal");
    expect(subnetCsv([n])).toContain("10.1.0.0/16,255.255.0.0");
    expect(ipv4(ipv4Number("255.255.255.255"))).toBe("255.255.255.255");
  });
});
