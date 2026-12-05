import { describe, expect, it } from "vitest";
import { escapeWifi, filterNetworks, qrAuthType, wifiErrorKind, wifiQrPayload } from "./logic";

describe("wifi qr", () => {
  it("escapes the special characters", () => {
    expect(escapeWifi(String.raw`a\b;c,d:e"f`)).toBe(String.raw`a\\b\;c\,d\:e\"f`);
    expect(escapeWifi("plain 中文 😀")).toBe("plain 中文 😀");
  });
  it("builds the join string", () => {
    expect(wifiQrPayload("Home", "pa;ss", "WPA2-Personal")).toBe(String.raw`WIFI:T:WPA;S:Home;P:pa\;ss;;`);
    expect(wifiQrPayload("A:B", 'p"q', "")).toBe(String.raw`WIFI:T:WPA;S:A\:B;P:p\"q;;`);
    expect(wifiQrPayload("家", "密码1234", "WPA3-Personal")).toBe("WIFI:T:WPA;S:家;P:密码1234;;");
  });
  it("uses WEP and nopass types", () => {
    expect(qrAuthType("WEP", true)).toBe("WEP");
    expect(qrAuthType("Open", false)).toBe("nopass");
    expect(wifiQrPayload("Coffee", "", "Open")).toBe("WIFI:T:nopass;S:Coffee;;");
  });
  it("quotes hex-looking values", () => {
    expect(wifiQrPayload("1234", "deadbeef", "WPA2-Personal")).toBe('WIFI:T:WPA;S:"1234";P:"deadbeef";;');
    expect(wifiQrPayload("12345g", "abc", "")).toBe('WIFI:T:WPA;S:12345g;P:"abc";;');
  });
});

describe("wifi errors", () => {
  it("classifies codes inside wrapped messages", () => {
    expect(wifiErrorKind(new Error("WIFI_CANCELLED"))).toBe("cancelled");
    expect(wifiErrorKind(new Error('{"message":"WIFI_DENIED"}'))).toBe("denied");
    expect(wifiErrorKind("WIFI_NOT_FOUND")).toBe("notFound");
    expect(wifiErrorKind(new Error("WIFI_UNSUPPORTED"))).toBe("unsupported");
    expect(wifiErrorKind(new Error("WIFI_NO_ADAPTER"))).toBe("noAdapter");
    expect(wifiErrorKind(new Error("boom"))).toBe("other");
    expect(wifiErrorKind(null)).toBe("other");
  });
});

describe("filterNetworks", () => {
  const list = [
    { ssid: "b-net", security: "", current: false },
    { ssid: "A-Net", security: "", current: false },
    { ssid: "zzz", security: "", current: true },
  ];
  it("puts the current network first and filters case-insensitively", () => {
    expect(filterNetworks(list, "").map((n) => n.ssid)).toEqual(["zzz", "A-Net", "b-net"]);
    expect(filterNetworks(list, " NET ").map((n) => n.ssid)).toEqual(["A-Net", "b-net"]);
    expect(filterNetworks(list, "x")).toEqual([]);
  });
});
