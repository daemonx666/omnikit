// Draw the landscape once per appearance. A fixed seed keeps the silhouettes stable across resizes.
type Point = [number, number];
const W = 1000,
  H = 252;
// Cache just the current bitmap (~4 MB). Do not retain a detached Vue subtree.
let painted: { key: string; pixels: ImageData } | undefined;
export function drawLandscape(canvas: HTMLCanvasElement, dark: boolean, accent: string) {
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  const c = ctx;
  const scale = 2;
  canvas.width = W * scale;
  canvas.height = H * scale;
  const key = String(dark) + accent;
  if (painted?.key === key) {
    c.putImageData(painted.pixels, 0, 0);
    return;
  }
  c.scale(scale, scale);
  let seed = 337844;
  const rand = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  const noise = () => rand() - 0.5;
  function gradient(y: number, stop: number, a: string, b: string) {
    const g = c.createLinearGradient(0, y, 0, stop);
    g.addColorStop(0, a);
    g.addColorStop(1, b);
    return g;
  }
  function path(points: Point[], color: string | CanvasGradient) {
    c.beginPath();
    for (const [x, y] of points) c.lineTo(x, y);
    c.closePath();
    c.fillStyle = color;
    c.fill();
  }
  function ridge(points: Point[], roughness: number) {
    const heights: number[] = [];
    function split(x: number, y: number, x2: number, y2: number) {
      if (x2 - x <= 1) {
        heights[x] = y;
        heights[x2] = y2;
        return;
      }
      const m = Math.floor((x + x2) / 2),
        z = y + ((y2 - y) * (m - x)) / (x2 - x) + noise() * roughness * Math.pow(x2 - x, 0.68);
      split(x, y, m, z);
      split(m, z, x2, y2);
    }
    for (let i = 1; i < points.length; i++) split(...points[i - 1], ...points[i]);
    return heights;
  }
  function layer(points: Point[], roughness: number, high: string, low: string, trees = 0) {
    const heights = ridge(points, roughness);
    const contour: Point[] = heights.map((y, x) => [x, y]);
    let top = H;
    for (const y of heights) top = Math.min(top, y);
    const ink = gradient(top, H, high, low);
    path([...contour, [W, H], [0, H]], ink);
    if (trees) {
      c.fillStyle = ink;
      for (let x = 0; x < W; x += 0.6 + rand() * trees * 0.08) {
        const y = heights[Math.floor(x)];
        if (y > H + trees) continue;
        const h = trees * (0.1 + Math.pow(rand(), 2) * 0.9);
        const w = Math.max(0.45, h * (0.075 + rand() * 0.09));
        const slant = noise() * h * 0.12;
        c.beginPath();
        c.moveTo(x + slant, y - h);
        for (let i = 1; i <= 7; i++) {
          c.lineTo(x + (w * i) / 7 + noise() * 0.65 + slant * (1 - i / 7), y - h + (h * i) / 7);
          c.lineTo(x + (w * i) / 15 + slant * (1 - i / 7), y - h + (h * i) / 7 - h * 0.015);
        }
        c.lineTo(x, y + 2);
        for (let i = 7; i > 0; i--) {
          c.lineTo(x - (w * i) / 7 + noise() * 0.7 + slant * (1 - i / 7), y - h + (h * i) / 7);
          c.lineTo(x - (w * i) / 15 + slant * (1 - i / 7), y - h + (h * (i - 1)) / 7);
        }
        c.closePath();
        c.fill();
      }
    }
    return heights;
  }
  const sky = gradient(0, H, dark ? "#23262b" : "#f7eee2", dark ? "#594239" : "#fff2d9");
  c.fillStyle = sky;
  c.fillRect(0, 0, W, H);
  const glow = c.createRadialGradient(574, 115, 23, 574, 115, 236);
  glow.addColorStop(0, dark ? "#ec764743" : "#ffb86856");
  glow.addColorStop(1, "#ef924100");
  c.fillStyle = glow;
  c.fillRect(0, 0, W, H);
  if (dark) {
    for (let i = 0; i < 90; i++) {
      c.fillStyle = "rgba(255,231,200," + rand() * 0.58 + ")";
      c.fillRect(rand() * W, rand() * 109, rand() * 1.5, 1);
    }
  }
  c.beginPath();
  c.arc(586, 102, 50, 0, 2 * Math.PI);
  c.fillStyle = gradient(52, 152, dark ? "#ffc38c" : accent, dark ? accent : "#ffbd7a");
  c.fill();
  for (let i = 0; i < 76; i++) {
    const x = rand() * W,
      y = rand() * 103 + 32;
    c.fillStyle = dark ? "#fbd2a912" : "#fffcf66e";
    c.fillRect(x, y, rand() * 84 + 3, rand() * 0.94 + 0.2);
  }
  layer(
    [
      [0, 164],
      [193, 144],
      [286, 119],
      [341, 135],
      [440, 89],
      [492, 120],
      [543, 99],
      [602, 122],
      [673, 80],
      [703, 92],
      [788, 60],
      [837, 86],
      [901, 57],
      [1000, 73],
    ],
    1.3,
    dark ? "#70534b" : "#e1baa3",
    dark ? "#423f42" : "#fcecdc",
  );
  const peaks = layer(
    [
      [0, 211],
      [227, 171],
      [344, 144],
      [443, 158],
      [547, 132],
      [617, 148],
      [678, 107],
      [716, 101],
      [746, 80],
      [777, 90],
      [830, 49],
      [857, 70],
      [880, 62],
      [936, 95],
      [1000, 80],
    ],
    1.26,
    dark ? "#826353" : "#b69480",
    dark ? "#393839" : "#f3d8be",
  );
  // Incised slopes along the illuminated face, with uninterrupted ridge lines.
  c.save();
  c.beginPath();
  peaks.forEach((y, x) => c.lineTo(x, y));
  c.lineTo(W, H);
  c.lineTo(0, H);
  c.closePath();
  c.clip();
  for (let x = 450; x < 1000; x += 1 + Math.floor(rand() * 4)) {
    const y = peaks[x],
      reach = rand() * rand() * 62 + 6;
    const lit = peaks[Math.min(x + 6, W)] - peaks[x - 6] < 0;
    const slope = (lit ? -1 : 1) * (0.55 + rand() * 0.8);
    c.beginPath();
    c.moveTo(x, y);
    for (let j = 1; j < reach; j += 2) c.lineTo(x + slope * j + noise() * j * 0.16, y + j);
    c.lineTo(x + (lit ? 4 : 2), y - 2);
    c.closePath();
    c.globalAlpha = (lit ? 0.1 : 0.04) + rand() * (lit ? 0.42 : 0.12);
    c.fillStyle = lit ? (dark ? "#eed7b6" : "#fff8eb") : "#423b3b";
    c.fill();
  }
  c.restore();
  layer(
    [
      [0, 181],
      [193, 126],
      [261, 139],
      [334, 118],
      [402, 149],
      [426, 144],
      [473, 161],
      [522, 150],
      [578, 179],
      [668, 144],
      [739, 124],
      [852, 97],
      [914, 127],
      [1000, 71],
    ],
    1.06,
    dark ? "#53494a" : "#a38977",
    dark ? "#383941" : "#f1d7bc",
    5,
  );
  layer(
    [
      [0, 173],
      [194, 149],
      [254, 173],
      [344, 158],
      [391, 177],
      [459, 155],
      [569, 193],
      [620, 171],
      [722, 160],
      [815, 123],
      [911, 151],
      [1000, 100],
    ],
    0.8,
    dark ? "#433d40" : "#847d74",
    dark ? "#5d4941" : "#e8d3bd",
    6,
  );
  c.fillStyle = gradient(174, 220, "#ffe9ca00", dark ? "#c697713d" : "#f8e5cdcf");
  c.fillRect(0, 174, W, H - 174);
  layer(
    [
      [0, 216],
      [193, 172],
      [296, 158],
      [356, 178],
      [430, 185],
      [527, 209],
      [588, 215],
      [698, 206],
      [815, 157],
      [868, 152],
      [914, 132],
      [1000, 108],
    ],
    0.65,
    dark ? "#2a2d32" : "#58615c",
    dark ? "#474248" : "#b8afa0",
    13,
  );
  // A narrow band of still water in the valley.
  c.fillStyle = gradient(210, H, dark ? "#a18163" : "#f2d7ad", dark ? "#655450" : "#cea98a");
  c.fillRect(384, 210, 515, 43);
  for (let i = 0; i < 220; i++) {
    const x = 390 + rand() * 455;
    c.fillStyle = Math.abs(x - 580) < 42 ? "#fff2bdad" : "#fff2df63";
    c.fillRect(x, 210 + rand() * 42, rand() * 25 + 0.5, rand() * 1.2);
  }
  layer(
    [
      [0, 225],
      [216, 178],
      [308, 172],
      [375, 190],
      [438, 207],
      [507, 217],
      [541, 230],
      [578, 260],
      [670, 232],
      [706, 211],
      [810, 190],
      [880, 155],
      [920, 163],
      [1000, 135],
    ],
    0.6,
    dark ? "#202328" : "#424944",
    dark ? "#272628" : "#777369",
    20,
  );
  layer(
    [
      [0, 270],
      [315, 210],
      [363, 227],
      [399, 232],
      [532, 271],
      [689, 251],
      [815, 214],
      [906, 191],
      [1000, 158],
    ],
    0.6,
    dark ? "#141719" : "#282e2c",
    dark ? "#16191a" : "#414542",
    39,
  );
  // Grain is baked into the local bitmap. There is no per-frame pixel work.
  const pixels = c.getImageData(0, 0, canvas.width, canvas.height);
  for (let i = 0; i < pixels.data.length; i += 4) {
    const delta = noise() * (dark ? 9 : 17);
    for (let channel = 0; channel < 3; channel++) pixels.data[i + channel] += delta;
  }
  painted = { key, pixels };
  c.putImageData(pixels, 0, 0);
}
