export class CidrError extends Error {
  constructor(public code: "address" | "prefix" | "mask" | "subnet" | "limit") {
    super(code);
  }
}
export function ipv4Number(value: string): number {
  const parts = value.trim().split(".");
  if (parts.length !== 4 || parts.some((p) => !/^(?:0|[1-9]\d{0,2})$/.test(p) || Number(p) > 255))
    throw new CidrError("address");
  return parts.reduce((n, p) => n * 256 + Number(p), 0);
}
export function ipv4(value: number): string {
  return [24, 16, 8, 0].map((s) => Math.floor(value / 2 ** s) % 256).join(".");
}
export function prefixMask(prefix: number): number {
  if (!Number.isInteger(prefix) || prefix < 0 || prefix > 32) throw new CidrError("prefix");
  return prefix === 0 ? 0 : 2 ** 32 - 2 ** (32 - prefix);
}
export function maskPrefix(mask: string): number {
  const n = ipv4Number(mask),
    binary = n.toString(2).padStart(32, "0");
  if (!/^1*0*$/.test(binary)) throw new CidrError("mask");
  return binary.indexOf("0") === -1 ? 32 : binary.indexOf("0");
}
export interface Network {
  address: string;
  prefix: number;
  network: number;
  broadcast: number;
  mask: number;
  wildcard: number;
  total: number;
  usable: number;
  first: number;
  last: number;
  cidr: string;
  normalized: boolean;
}
export function parseCidr(value: string): Network {
  const parts = value.trim().split("/");
  if (parts.length !== 2) throw new CidrError("prefix");
  const address = ipv4Number(parts[0]!),
    tail = parts[1]!;
  const prefix = tail.includes(".") ? maskPrefix(tail) : /^\d{1,2}$/.test(tail) ? Number(tail) : NaN;
  const mask = prefixMask(prefix),
    total = 2 ** (32 - prefix),
    network = Math.floor(address / total) * total,
    broadcast = network + total - 1;
  return {
    address: ipv4(address),
    prefix,
    network,
    broadcast,
    mask,
    wildcard: 2 ** 32 - 1 - mask,
    total,
    usable: prefix >= 31 ? total : total - 2,
    first: prefix >= 31 ? network : network + 1,
    last: prefix >= 31 ? broadcast : broadcast - 1,
    cidr: `${ipv4(network)}/${prefix}`,
    normalized: address !== network,
  };
}
export function splitNetwork(network: Network, target: number, limit = 256): { total: number; rows: Network[] } {
  if (!Number.isInteger(target) || target < network.prefix || target > 32) throw new CidrError("subnet");
  if (!Number.isInteger(limit) || limit < 1 || limit > 256) throw new CidrError("limit");
  const total = 2 ** (target - network.prefix),
    size = 2 ** (32 - target);
  return {
    total,
    rows: Array.from({ length: Math.min(limit, total) }, (_, i) =>
      parseCidr(`${ipv4(network.network + i * size)}/${target}`),
    ),
  };
}
export type Relation = "inside" | "contains" | "equal" | "outside";
export function compareNetwork(network: Network, input: string): { cidr: string; relation: Relation } {
  const other = parseCidr(input.includes("/") ? input : `${input}/32`);
  const relation =
    network.network === other.network && network.prefix === other.prefix
      ? "equal"
      : other.network >= network.network && other.broadcast <= network.broadcast
        ? "inside"
        : other.network <= network.network && other.broadcast >= network.broadcast
          ? "contains"
          : "outside";
  return { cidr: other.cidr, relation };
}
export function subnetCsv(rows: Network[]): string {
  return (
    "CIDR,Netmask,First host,Last host,Broadcast,Addresses,Usable\r\n" +
    rows
      .map((n) => [n.cidr, ipv4(n.mask), ipv4(n.first), ipv4(n.last), ipv4(n.broadcast), n.total, n.usable].join(","))
      .join("\r\n")
  );
}
