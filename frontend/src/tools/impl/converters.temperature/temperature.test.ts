import { describe, expect, it } from "vitest";
import { belowAbsoluteZero, convertTemperature } from "./temperature";

describe("temperature", () => {
  it("converts water points", () => {
    const boil = convertTemperature(100, "C");
    expect(boil.F).toBe(212);
    expect(boil.K).toBe(373.15);
    expect(boil.R).toBe(671.67);
    expect(boil.Re).toBe(80);
    const freeze = convertTemperature(32, "F");
    expect(freeze.C).toBe(0);
    expect(freeze.K).toBe(273.15);
  });
  it("-40 is the same in C and F", () => {
    expect(convertTemperature(-40, "C").F).toBe(-40);
    expect(convertTemperature(-40, "F").C).toBe(-40);
  });
  it("absolute zero in every scale", () => {
    const z = convertTemperature(0, "K");
    expect(z.C).toBe(-273.15);
    expect(z.F).toBe(-459.67);
    expect(z.R).toBe(0);
    expect(z.Re).toBe(-218.52);
  });
  it("works from Rankine and Réaumur", () => {
    expect(convertTemperature(491.67, "R").C).toBe(0);
    expect(convertTemperature(80, "Re").C).toBe(100);
    expect(convertTemperature(37, "C").F).toBe(98.6);
  });
  it("warns below absolute zero", () => {
    expect(belowAbsoluteZero(-273.15, "C")).toBe(false);
    expect(belowAbsoluteZero(-273.16, "C")).toBe(true);
    expect(belowAbsoluteZero(-459.67, "F")).toBe(false);
    expect(belowAbsoluteZero(-460, "F")).toBe(true);
    expect(belowAbsoluteZero(-1, "K")).toBe(true);
    expect(belowAbsoluteZero(0, "R")).toBe(false);
  });
});
