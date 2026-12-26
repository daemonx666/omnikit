import type { LocalFolder } from "./folders";
export function examplePair(): [LocalFolder, LocalFolder] {
  function sample(next: boolean): LocalFolder {
    const files = new Map<string, File>();
    function add(path: string, value: string) {
      files.set(path, new File([value], path.split("/").pop()!, { type: "text/plain" }));
    }
    add(
      "config/gateway.json",
      JSON.stringify(
        {
          service: "gateway",
          release: { tag: next ? "v2.9.0" : "v2.8.0", replicas: next ? 5 : 3 },
          routing: next ? { timeoutMs: 2500, retry: true } : { timeoutMs: 1500, legacyPort: 8080 },
          regions: next ? ["cn-east", "cn-north", "cn-south"] : ["cn-east", "cn-north"],
        },
        null,
        2,
      ) + "\n",
    );
    add(
      "deploy/values.yaml",
      [
        "service: gateway",
        "deployment:",
        "  replicas: " + (next ? 5 : 3),
        "  maxUnavailable: 1",
        "resources:",
        "  memory: " + (next ? "1Gi" : "512Mi"),
        "  cpu: 250m",
        "",
      ].join("\n"),
    );
    add(
      "data/regions.csv",
      "id,region,instances\n001,cn-east," + (next ? "5" : "3") + "\n002,cn-north,2\n" + (next ? "003,cn-south,3\n" : ""),
    );
    if (next) {
      add("config/retry.json", '{"attempts":3,"backoff":200}\n');
      add("docs/rollout.md", "# Release checklist\n\nVerify regional traffic before rollout.\n");
    } else add("config/legacy.conf", "listen=8080\n");
    add("README.md", "# Gateway\n");
    add("scripts/healthcheck.sh", "# local health check\n");
    add("deploy/service.yaml", "kind: Service\nmetadata:\n  name: gateway\n");
    add(".git/HEAD", next ? "ref: refs/heads/release\n" : "ref: refs/heads/main\n");
    return { type: "local", example: true, name: next ? "gateway-2.9.0" : "gateway-2.8.0", files };
  }
  return [sample(false), sample(true)];
}
