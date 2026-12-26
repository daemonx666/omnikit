// A pair of local, deliberately different design specimens for the explicit sample action.
export function specimen(revised: boolean) {
  const canvas = document.createElement("canvas");
  canvas.width = 1160;
  canvas.height = 550;
  const ctx = canvas.getContext("2d")!;
  ctx.fillStyle = "#f1f5fb";
  ctx.fillRect(0, 0, 1160, 550);
  ctx.fillStyle = "#fff";
  ctx.beginPath();
  ctx.roundRect(52, 48, 1056, 454, 30);
  ctx.fill();
  const tone = revised ? "#3d63e9" : "#18897e";
  ctx.font = "600 28px system-ui";
  ctx.fillStyle = "#202d48";
  ctx.fillText("API requests", 106, 122);
  ctx.font = "500 21px system-ui";
  ctx.fillStyle = "#748098";
  ctx.fillText("Last 24 hours", 913, 121);
  ctx.fillStyle = "#102244";
  ctx.font = "bold 48px system-ui";
  ctx.fillText(revised ? "142,593" : "128,394", 106, 192);
  ctx.fillStyle = tone;
  ctx.font = "600 24px system-ui";
  ctx.fillText(revised ? "+ 18.2%" : "+ 6.4%", 342, 187);
  ctx.strokeStyle = "#e6ecf7";
  ctx.lineWidth = 2;
  for (const y of [245, 309, 373, 437]) {
    ctx.beginPath();
    ctx.moveTo(106, y);
    ctx.lineTo(1054, y);
    ctx.stroke();
  }
  const path = new Path2D(
    "M106 402 C180 402 196 292 270 330 S350 414 431 377 S538 235 610 307 S690 419 788 320 " +
      (revised ? "S923 325 1054 220" : "S918 288 1054 302"),
  );
  ctx.strokeStyle = tone;
  ctx.lineWidth = 6;
  ctx.stroke(path);
  const gradient = ctx.createLinearGradient(0, 235, 0, 437);
  gradient.addColorStop(0, tone + "55");
  gradient.addColorStop(1, tone + "04");
  path.lineTo(1054, 437);
  path.lineTo(106, 437);
  path.closePath();
  ctx.fillStyle = gradient;
  ctx.fill(path);
  return ctx.getImageData(0, 0, 1160, 550);
}
