// Pure geometry for the monitor canvas (DESIGN.md §6). No DOM access here so
// it can be unit-tested. The backend is authoritative for real positions; this
// only projects desktop rectangles into canvas space.

export interface DesktopRect {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface CanvasTile {
  id: string;
  left: number;
  top: number;
  width: number;
  height: number;
}

export interface CanvasLayout {
  tiles: CanvasTile[];
  /** canvas pixels per desktop pixel */
  scale: number;
}

/**
 * Fits all desktop rectangles into a viewport of viewWidth x viewHeight with
 * the given padding, using a single uniform scale (aspect ratios are never
 * distorted) and centering the bounding box.
 */
export function fitToViewport(
  rects: DesktopRect[],
  viewWidth: number,
  viewHeight: number,
  padding = 24,
): CanvasLayout {
  if (rects.length === 0 || viewWidth <= 0 || viewHeight <= 0) {
    return { tiles: [], scale: 0 };
  }
  const minX = Math.min(...rects.map((r) => r.x));
  const minY = Math.min(...rects.map((r) => r.y));
  const maxX = Math.max(...rects.map((r) => r.x + r.width));
  const maxY = Math.max(...rects.map((r) => r.y + r.height));
  const boxW = maxX - minX;
  const boxH = maxY - minY;
  const availW = Math.max(viewWidth - padding * 2, 1);
  const availH = Math.max(viewHeight - padding * 2, 1);
  const scale = Math.min(availW / boxW, availH / boxH);
  const offsetX = (viewWidth - boxW * scale) / 2;
  const offsetY = (viewHeight - boxH * scale) / 2;
  return {
    scale,
    tiles: rects.map((r) => ({
      id: r.id,
      left: offsetX + (r.x - minX) * scale,
      top: offsetY + (r.y - minY) * scale,
      width: r.width * scale,
      height: r.height * scale,
    })),
  };
}
