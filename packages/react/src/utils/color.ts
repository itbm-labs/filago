type RGB = [red: number, green: number, blue: number];

function hexToRGB(hex: string): RGB {
  const value = parseInt(hex.slice(1), 16);
  return [value >> 16, (value >> 8) & 255, value & 255];
}

function rgbToHSL(rgb: RGB): [hue: number, saturation: number, lightness: number] {
  const [r, g, b] = rgb.map((part) => part / 255);
  const max = Math.max(r, g, b);
  const range = max - Math.min(r, g, b);
  const lightness = max - range / 2;
  if (range === 0) return [0, 0, lightness * 100];
  const sector = max === r ? (g - b) / range : max === g ? 2 + (b - r) / range : 4 + (r - g) / range;
  return [
    (sector * 60 + 360) % 360,
    (range / (1 - Math.abs(2 * lightness - 1))) * 100,
    lightness * 100,
  ];
}

function hslToRGB(hue: number, saturation: number, lightness: number): RGB {
  const l = lightness / 100;
  const amount = (saturation / 100) * Math.min(l, 1 - l);
  const channel = (offset: number) => {
    const k = (offset + hue / 30) % 12;
    return Math.round(255 * (l - amount * Math.max(-1, Math.min(k - 3, 9 - k, 1))));
  };
  return [channel(0), channel(8), channel(4)];
}

/** Writes a color such as "#f59e0b" as CSS text in the format hex, rgb, rgba, or hsl. */
export function formatColor(hex: string, format = 'hex'): string {
  const rgb = hexToRGB(hex);
  if (format === 'rgb') return `rgb(${rgb.join(', ')})`;
  if (format === 'rgba') return `rgba(${rgb.join(', ')}, 1)`;
  if (format === 'hsl') {
    const [hue, saturation, lightness] = rgbToHSL(rgb).map(Math.round);
    return `hsl(${hue}, ${saturation}%, ${lightness}%)`;
  }
  return hex;
}

/** Reads hex, rgb(), rgba(), or hsl() text as "#rrggbb". Returns null for other text. */
export function parseColor(text: string): string | null {
  const color = text.trim().toLowerCase();
  if (/^#[0-9a-f]{6}$/.test(color)) return color;
  if (/^#[0-9a-f]{3}$/.test(color)) return color.replace(/[0-9a-f]/g, '$&$&');
  const match = /^(rgb|hsl)a?\(([^)]+)\)$/.exec(color);
  if (!match) return null;
  const parts = match[2].split(/[\s,/]+/).filter(Boolean).slice(0, 3).map(parseFloat);
  if (parts.length < 3 || parts.some(Number.isNaN)) return null;
  const [a, b, c] = parts;
  const rgb = match[1] === 'hsl' ? hslToRGB(a, b, c) : [a, b, c];
  const channel = (part: number) =>
    Math.max(0, Math.min(255, Math.round(part))).toString(16).padStart(2, '0');
  return `#${rgb.map(channel).join('')}`;
}
