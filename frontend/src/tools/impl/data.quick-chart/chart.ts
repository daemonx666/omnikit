export type ChartKind = "bar" | "barH" | "stacked" | "line" | "area" | "pie" | "doughnut";
export const CHART_KINDS: ChartKind[] = ["bar", "barH", "stacked", "line", "area", "pie", "doughnut"];

/** Categorical colors readable on both light and dark backgrounds (mid lightness). */
export const PALETTE = ["#4e79a7", "#f28e2b", "#e15759", "#76b7b2", "#59a14f", "#edc948", "#b07aa1", "#ff9da7", "#9c755f", "#bab0ac"];

export interface Series {
  name: string;
  values: (number | null)[];
}

export interface ChartSpec {
  kind: ChartKind;
  labels: string[];
  series: Series[];
  title: string;
  legend: boolean;
  dataLabels: boolean;
}

export interface ChartTheme {
  text: string;
  grid: string;
}

export const color = (i: number) => PALETTE[i % PALETTE.length];
const withAlpha = (hex: string, alpha: string) => hex + alpha;

export const isCircular = (k: ChartKind) => k === "pie" || k === "doughnut";

/** Chart.js configuration for the spec (plain object; Chart.js is imported lazily by the page). */
export function buildConfig(spec: ChartSpec, theme: ChartTheme, animate = false) {
  const circular = isCircular(spec.kind);
  const series = circular ? spec.series.slice(0, 1) : spec.series;

  const datasets = series.map((s, i) => {
    const c = color(i);
    if (circular) {
      return {
        label: s.name,
        data: s.values,
        backgroundColor: spec.labels.map((_, j) => color(j)),
        borderColor: "rgba(128,128,128,0.35)",
        borderWidth: 1,
      };
    }
    if (spec.kind === "line" || spec.kind === "area") {
      return {
        label: s.name,
        data: s.values,
        borderColor: c,
        backgroundColor: withAlpha(c, spec.kind === "area" ? "55" : "ff"),
        fill: spec.kind === "area" ? "origin" : false,
        tension: 0.2,
        pointRadius: 3,
        borderWidth: 2,
      };
    }
    return { label: s.name, data: s.values, backgroundColor: c, borderColor: c, borderWidth: 1 };
  });

  const stacked = spec.kind === "stacked";
  const horizontal = spec.kind === "barH";
  const axis = (extra: Record<string, unknown> = {}) => ({
    ticks: { color: theme.text },
    grid: { color: theme.grid },
    border: { color: theme.grid },
    ...extra,
  });
  const scales = circular
    ? {}
    : { x: axis(stacked ? { stacked: true } : {}), y: axis({ beginAtZero: true, ...(stacked ? { stacked: true } : {}) }) };

  return {
    type: (circular ? spec.kind : spec.kind === "line" || spec.kind === "area" ? "line" : "bar") as "bar" | "line" | "pie" | "doughnut",
    data: { labels: spec.labels, datasets },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: animate ? undefined : (false as const),
      indexAxis: horizontal ? ("y" as const) : ("x" as const),
      layout: { padding: { top: spec.dataLabels ? 16 : 4, right: horizontal && spec.dataLabels ? 28 : 4 } },
      plugins: {
        title: { display: !!spec.title, text: spec.title, color: theme.text, font: { size: 16, weight: "bold" as const } },
        legend: { display: spec.legend, labels: { color: theme.text } },
      },
      scales,
    },
    __valueLabels: spec.dataLabels,
    __stacked: stacked,
    __horizontal: horizontal,
  };
}

export function formatValue(v: number): string {
  const abs = Math.abs(v);
  if (abs >= 1e6 || (abs > 0 && abs < 0.01)) return v.toExponential(2).replace(/\.?0+e/, "e");
  return String(Math.round(v * 100) / 100);
}

/** Minimal data-label plugin (no extra dependency). Draws values next to bars, points and slices. */
export function valueLabelsPlugin(textColor: string, stacked: boolean, horizontal: boolean) {
  return {
    id: "valueLabels",
    afterDatasetsDraw(chart: any) {
      const ctx: CanvasRenderingContext2D = chart.ctx;
      const circular = chart.config.type === "pie" || chart.config.type === "doughnut";
      ctx.save();
      ctx.font = "11px -apple-system, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif";
      chart.data.datasets.forEach((ds: any, di: number) => {
        const meta = chart.getDatasetMeta(di);
        if (meta.hidden) return;
        meta.data.forEach((el: any, i: number) => {
          const v = ds.data[i];
          if (v === null || v === undefined || Number.isNaN(v)) return;
          const p = el.getCenterPoint ? el.getCenterPoint() : { x: el.x, y: el.y };
          let { x, y } = p;
          ctx.fillStyle = textColor;
          if (circular || stacked) {
            ctx.textAlign = "center";
            ctx.textBaseline = "middle";
            ctx.fillStyle = "#111";
          } else if (horizontal) {
            x = el.x + (v < 0 ? -4 : 4);
            ctx.textAlign = v < 0 ? "right" : "left";
            ctx.textBaseline = "middle";
          } else {
            y = el.y + (v < 0 ? 4 : -4);
            ctx.textAlign = "center";
            ctx.textBaseline = v < 0 ? "top" : "bottom";
          }
          ctx.fillText(formatValue(v), x, y);
        });
      });
      ctx.restore();
    },
  };
}
