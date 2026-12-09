import type React from 'react';
import type { ColorPalette, ResponsiveSpan } from '@filago/core';

interface TailwindScale {
  50: string;
  100: string;
  200: string;
  400: string;
  500: string;
  600: string;
  700: string;
  800: string;
  900: string;
  950: string;
}

const TAILWIND_PALETTES: Record<string, TailwindScale> = {
  amber: {
    50: '#fffbeb',
    100: '#fef3c7',
    200: '#fde68a',
    400: '#fbbf24',
    500: '#f59e0b',
    600: '#d97706',
    700: '#b45309',
    800: '#92400e',
    900: '#78350f',
    950: '#451a03',
  },
  rose: {
    50: '#fff1f2',
    100: '#ffe4e6',
    200: '#fecdd3',
    400: '#fb7185',
    500: '#f43f5e',
    600: '#e11d48',
    700: '#be123c',
    800: '#9f1239',
    900: '#881337',
    950: '#4c0519',
  },
  emerald: {
    50: '#ecfdf5',
    100: '#d1fae5',
    200: '#a7f3d0',
    400: '#34d399',
    500: '#10b981',
    600: '#059669',
    700: '#047857',
    800: '#065f46',
    900: '#064e3b',
    950: '#022c22',
  },
  sky: {
    50: '#f0f9ff',
    100: '#e0f2fe',
    200: '#bae6fd',
    400: '#38bdf8',
    500: '#0ea5e9',
    600: '#0284c7',
    700: '#0369a1',
    800: '#075985',
    900: '#0c4a6e',
    950: '#082f49',
  },
  zinc: {
    50: '#fafafa',
    100: '#f4f4f5',
    200: '#e4e4e7',
    400: '#a1a1aa',
    500: '#71717a',
    600: '#52525b',
    700: '#3f3f46',
    800: '#27272a',
    900: '#18181b',
    950: '#09090b',
  },
  indigo: {
    50: '#eef2ff',
    100: '#e0e7ff',
    200: '#c7d2fe',
    400: '#818cf8',
    500: '#6366f1',
    600: '#4f46e5',
    700: '#4338ca',
    800: '#3730a3',
    900: '#312e81',
    950: '#1e1b4b',
  },
  blue: {
    50: '#eff6ff',
    100: '#dbeafe',
    200: '#bfdbfe',
    400: '#60a5fa',
    500: '#3b82f6',
    600: '#2563eb',
    700: '#1d4ed8',
    800: '#1e40af',
    900: '#1e3a8a',
    950: '#172554',
  },
  violet: {
    50: '#f5f3ff',
    100: '#ede9fe',
    200: '#ddd6fe',
    400: '#a78bfa',
    500: '#8b5cf6',
    600: '#7c3aed',
    700: '#6d28d9',
    800: '#5b21b6',
    900: '#4c1d95',
    950: '#2e1065',
  },
  purple: {
    50: '#faf5ff',
    100: '#f3e8ff',
    200: '#e9d5ff',
    400: '#c084fc',
    500: '#a855f7',
    600: '#9333ea',
    700: '#7e22ce',
    800: '#6b21a8',
    900: '#581c87',
    950: '#3b0764',
  },
  pink: {
    50: '#fdf2f8',
    100: '#fce7f3',
    200: '#fbcfe8',
    400: '#f472b6',
    500: '#ec4899',
    600: '#db2777',
    700: '#be185d',
    800: '#9d174d',
    900: '#831843',
    950: '#500724',
  },
  red: {
    50: '#fef2f2',
    100: '#fee2e2',
    200: '#fecaca',
    400: '#f87171',
    500: '#ef4444',
    600: '#dc2626',
    700: '#b91c1c',
    800: '#991b1b',
    900: '#7f1d1d',
    950: '#450a0a',
  },
  orange: {
    50: '#fff7ed',
    100: '#ffedd5',
    200: '#fed7aa',
    400: '#fb923c',
    500: '#f97316',
    600: '#ea580c',
    700: '#c2410c',
    800: '#9a3412',
    900: '#7c2d12',
    950: '#431407',
  },
  yellow: {
    50: '#fefce8',
    100: '#fef9c3',
    200: '#fef08a',
    400: '#facc15',
    500: '#eab308',
    600: '#ca8a04',
    700: '#a16207',
    800: '#854d0e',
    900: '#713f12',
    950: '#422006',
  },
  lime: {
    50: '#f7fee7',
    100: '#ecfccb',
    200: '#d9f99d',
    400: '#a3e635',
    500: '#84cc16',
    600: '#65a30d',
    700: '#4d7c0f',
    800: '#3f6212',
    900: '#365314',
    950: '#1a2e05',
  },
  green: {
    50: '#f0fdf4',
    100: '#dcfce7',
    200: '#bbf7d0',
    400: '#4ade80',
    500: '#22c55e',
    600: '#16a34a',
    700: '#15803d',
    800: '#166534',
    900: '#14532d',
    950: '#052e16',
  },
  teal: {
    50: '#f0fdfa',
    100: '#ccfbf1',
    200: '#99f6e4',
    400: '#2dd4bf',
    500: '#14b8a6',
    600: '#0d9488',
    700: '#0f766e',
    800: '#115e59',
    900: '#134e4a',
    950: '#042f2e',
  },
  cyan: {
    50: '#ecfeff',
    100: '#cffafe',
    200: '#a5f3fc',
    400: '#22d3ee',
    500: '#06b6d4',
    600: '#0891b2',
    700: '#0e7490',
    800: '#155e75',
    900: '#164e63',
    950: '#083344',
  },
  slate: {
    50: '#f8fafc',
    100: '#f1f5f9',
    200: '#e2e8f0',
    400: '#94a3b8',
    500: '#64748b',
    600: '#475569',
    700: '#334155',
    800: '#1e293b',
    900: '#0f172a',
    950: '#020617',
  },
  gray: {
    50: '#f9fafb',
    100: '#f3f4f6',
    200: '#e5e7eb',
    400: '#9ca3af',
    500: '#6b7280',
    600: '#4b5563',
    700: '#374151',
    800: '#1f2937',
    900: '#111827',
    950: '#030712',
  },
  neutral: {
    50: '#fafafa',
    100: '#f5f5f5',
    200: '#e5e5e5',
    400: '#a3a3a3',
    500: '#737373',
    600: '#525252',
    700: '#404040',
    800: '#262626',
    900: '#171717',
    950: '#0a0a0a',
  },
  stone: {
    50: '#fafaf9',
    100: '#f5f5f4',
    200: '#e7e5e4',
    400: '#a8a29e',
    500: '#78716c',
    600: '#57534e',
    700: '#44403c',
    800: '#292524',
    900: '#1c1917',
    950: '#0c0a09',
  },
};

function resolvePaletteScale(colorValue: string | undefined, fallback: string): TailwindScale {
  const raw = (colorValue || '').trim();
  const key = raw.toLowerCase();
  if (key && TAILWIND_PALETTES[key]) {
    return TAILWIND_PALETTES[key];
  }
  if (raw && (/^#|^(rgb|hsl|oklch|oklab|color)\(/i.test(raw) || /^[a-z]+$/i.test(raw))) {
    // Allow raw CSS color strings (hex, rgb, hsl, oklch) with graceful derived tints/shades.
    return {
      50: `color-mix(in srgb, ${raw} 10%, white)`,
      100: `color-mix(in srgb, ${raw} 18%, white)`,
      200: `color-mix(in srgb, ${raw} 32%, white)`,
      400: `color-mix(in srgb, ${raw} 82%, white)`,
      500: raw,
      600: raw,
      700: `color-mix(in srgb, ${raw} 85%, black)`,
      800: `color-mix(in srgb, ${raw} 70%, black)`,
      900: `color-mix(in srgb, ${raw} 55%, black)`,
      950: `color-mix(in srgb, ${raw} 35%, black)`,
    };
  }
  return TAILWIND_PALETTES[fallback] ?? TAILWIND_PALETTES.amber;
}

/**
 * Maps PanelConfig.colors (Tailwind v4 color names or raw CSS color strings)
 * onto inline CSS custom properties applied to `.fg-shell`.
 */
export function buildThemeVariables(colors?: ColorPalette): React.CSSProperties {
  const vars: Record<string, string> = {};
  if (!colors) return vars as React.CSSProperties;

  const primary = resolvePaletteScale(colors.primary, 'amber');
  vars['--fg-primary-50'] = primary[50];
  vars['--fg-primary-100'] = primary[100];
  vars['--fg-primary-200'] = primary[200];
  vars['--fg-primary-400'] = primary[400];
  vars['--fg-primary-500'] = primary[500];
  vars['--fg-primary-600'] = primary[600];
  vars['--fg-primary-700'] = primary[700];
  vars['--fg-primary-800'] = primary[800];
  vars['--fg-primary-900'] = primary[900];
  vars['--fg-primary-950'] = primary[950];

  const danger = resolvePaletteScale(colors.danger, 'rose');
  vars['--fg-danger-50'] = danger[50];
  vars['--fg-danger-100'] = danger[100];
  vars['--fg-danger-500'] = danger[500];
  vars['--fg-danger-600'] = danger[600];
  vars['--fg-danger-700'] = danger[700];

  const success = resolvePaletteScale(colors.success, 'emerald');
  vars['--fg-success-50'] = success[50];
  vars['--fg-success-100'] = success[100];
  vars['--fg-success-500'] = success[500];
  vars['--fg-success-600'] = success[600];
  vars['--fg-success-700'] = success[700];

  const warning = resolvePaletteScale(colors.warning, 'amber');
  vars['--fg-warning-50'] = warning[50];
  vars['--fg-warning-100'] = warning[100];
  vars['--fg-warning-500'] = warning[500];
  vars['--fg-warning-600'] = warning[600];
  vars['--fg-warning-700'] = warning[700];

  const info = resolvePaletteScale(colors.info, 'sky');
  vars['--fg-info-50'] = info[50];
  vars['--fg-info-100'] = info[100];
  vars['--fg-info-500'] = info[500];
  vars['--fg-info-600'] = info[600];
  vars['--fg-info-700'] = info[700];

  const gray = resolvePaletteScale(colors.gray, 'zinc');
  vars['--fg-gray-50'] = gray[50];
  vars['--fg-gray-100'] = gray[100];
  vars['--fg-gray-200'] = gray[200];
  vars['--fg-gray-400'] = gray[400];
  vars['--fg-gray-500'] = gray[500];
  vars['--fg-gray-600'] = gray[600];
  vars['--fg-gray-700'] = gray[700];
  vars['--fg-gray-800'] = gray[800];
  vars['--fg-gray-900'] = gray[900];
  vars['--fg-gray-950'] = gray[950];

  return vars as React.CSSProperties;
}

/**
 * Parses a Go/Filament-style poll interval string ("10s", "500ms", "2m", "1h") into milliseconds.
 */
export function parsePollIntervalMs(interval?: string): number | null {
  if (!interval) return null;
  const trimmed = interval.trim().toLowerCase();
  if (!trimmed) return null;
  const match = /^(\d+(?:\.\d+)?)(ms|s|m|h)?$/.exec(trimmed);
  if (!match) return null;
  const num = Number(match[1]);
  if (!Number.isFinite(num) || num <= 0) return null;
  const unit = match[2] ?? 's';
  let ms = num * 1000;
  if (unit === 'ms') ms = num;
  else if (unit === 'm') ms = num * 60_000;
  else if (unit === 'h') ms = num * 3_600_000;
  return Math.max(1000, Math.round(ms));
}

function positiveSpan(value: number | undefined): number | undefined {
  if (typeof value !== 'number' || !Number.isFinite(value) || value <= 0) return undefined;
  return Math.round(value);
}

/**
 * Resolves the effective positive column/grid count from a ResponsiveSpan,
 * ignoring zero values emitted by Go encoding/json/v2 for unset breakpoints.
 */
export function resolveResponsiveCount(span?: ResponsiveSpan, fallback = 1): number {
  if (!span) return Math.max(1, fallback);
  const chosen =
    positiveSpan(span.lg) ??
    positiveSpan(span.md) ??
    positiveSpan(span.sm) ??
    positiveSpan(span.default) ??
    positiveSpan(span.xl);
  return Math.max(1, chosen ?? fallback);
}

export function clampSpan(value: number | undefined, max = 12): number | undefined {
  const pos = positiveSpan(value);
  if (pos === undefined) return undefined;
  return Math.min(Math.max(1, max), Math.max(1, pos));
}

/**
 * Computes responsive grid-column span styling from wire.ResponsiveSpan, clamping 1..12
 * (or spanning full width `1 / -1` when requested span meets or exceeds parentColumns).
 */
export function resolveColumnSpanStyle(
  span?: ResponsiveSpan,
  parentColumns?: number,
): React.CSSProperties {
  if (!span) return {};
  const maxCols = parentColumns && parentColumns > 0 ? Math.min(12, parentColumns) : 12;
  const chosen =
    positiveSpan(span.lg) ??
    positiveSpan(span.md) ??
    positiveSpan(span.sm) ??
    positiveSpan(span.default) ??
    positiveSpan(span.xl);
  if (!chosen) return {};

  const clampedDefault = clampSpan(positiveSpan(span.default) ?? chosen, maxCols) ?? 1;
  const clampedSm = clampSpan(span.sm, maxCols);
  const clampedMd = clampSpan(span.md, maxCols);
  const clampedLg = clampSpan(span.lg, maxCols);
  const clampedXl = clampSpan(span.xl, maxCols);
  const effective = clampSpan(chosen, maxCols) ?? 1;

  const isFull = chosen >= 12 || (parentColumns !== undefined && chosen >= parentColumns);

  const style: Record<string, string | number> = {
    gridColumn: isFull ? '1 / -1' : `span ${effective} / span ${effective}`,
    '--fg-span-default': isFull ? '1 / -1' : `span ${clampedDefault} / span ${clampedDefault}`,
  };
  if (clampedSm !== undefined) {
    style['--fg-span-sm'] =
      (positiveSpan(span.sm) ?? 0) >= 12 ||
      (parentColumns !== undefined && (positiveSpan(span.sm) ?? 0) >= parentColumns)
        ? '1 / -1'
        : `span ${clampedSm} / span ${clampedSm}`;
  }
  if (clampedMd !== undefined) {
    style['--fg-span-md'] =
      (positiveSpan(span.md) ?? 0) >= 12 ||
      (parentColumns !== undefined && (positiveSpan(span.md) ?? 0) >= parentColumns)
        ? '1 / -1'
        : `span ${clampedMd} / span ${clampedMd}`;
  }
  if (clampedLg !== undefined) {
    style['--fg-span-lg'] =
      (positiveSpan(span.lg) ?? 0) >= 12 ||
      (parentColumns !== undefined && (positiveSpan(span.lg) ?? 0) >= parentColumns)
        ? '1 / -1'
        : `span ${clampedLg} / span ${clampedLg}`;
  }
  if (clampedXl !== undefined) {
    style['--fg-span-xl'] =
      (positiveSpan(span.xl) ?? 0) >= 12 ||
      (parentColumns !== undefined && (positiveSpan(span.xl) ?? 0) >= parentColumns)
        ? '1 / -1'
        : `span ${clampedXl} / span ${clampedXl}`;
  }
  return style as React.CSSProperties;
}

export function semanticColorText(color?: string): string | undefined {
  if (!color) return undefined;
  switch (color) {
    case 'primary':
      return 'var(--fg-primary-600)';
    case 'danger':
      return 'var(--fg-danger-600)';
    case 'success':
      return 'var(--fg-success-600)';
    case 'warning':
      return 'var(--fg-warning-600)';
    case 'info':
      return 'var(--fg-info-600)';
    case 'gray':
      return 'var(--fg-text-muted)';
    default:
      return color;
  }
}

export function semanticColorSolid(color?: string): string {
  switch (color) {
    case 'primary':
      return 'var(--fg-primary-500)';
    case 'danger':
      return 'var(--fg-danger-500)';
    case 'success':
      return 'var(--fg-success-500)';
    case 'warning':
      return 'var(--fg-warning-500)';
    case 'info':
      return 'var(--fg-info-500)';
    case 'gray':
      return 'var(--fg-gray-600)';
    default:
      return color || 'var(--fg-primary-500)';
  }
}

/**
 * Applies a Filament-compatible client input mask:
 * - `"money"` formats numeric currency values with thousands grouping and decimal precision
 * - Pattern strings (`9` digit, `a` letter, `*` alphanumeric)
 */
export function applyInputMask(raw: string, mask: string, decimals = 2): string {
  if (!mask) return raw;
  if (mask === 'money') {
    const cleaned = raw.replace(/[^0-9.,-]/g, '');
    if (!cleaned) return '';
    const negative = cleaned.startsWith('-');
    const normalized = cleaned.replace(/-/g, '').replace(/,/g, '');
    const parts = normalized.split('.');
    const intDigits = (parts[0] ?? '').replace(/^0+(?=\d)/, '');
    const grouped = intDigits.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
    if (parts.length > 1 && decimals > 0) {
      const frac = parts.slice(1).join('').slice(0, decimals);
      return `${negative ? '-' : ''}${grouped || '0'}.${frac}`;
    }
    return `${negative ? '-' : ''}${grouped}`;
  }
  const cleanChars: string[] = [];
  for (const ch of raw) {
    if (/[a-zA-Z0-9]/.test(ch)) {
      cleanChars.push(ch);
    }
  }
  let out = '';
  let ci = 0;
  for (let mi = 0; mi < mask.length && ci < cleanChars.length; mi++) {
    const m = mask[mi];
    if (m === '9') {
      while (ci < cleanChars.length && !/[0-9]/.test(cleanChars[ci])) ci++;
      if (ci < cleanChars.length) out += cleanChars[ci++];
    } else if (m === 'a') {
      while (ci < cleanChars.length && !/[a-zA-Z]/.test(cleanChars[ci])) ci++;
      if (ci < cleanChars.length) out += cleanChars[ci++];
    } else if (m === '*') {
      out += cleanChars[ci++];
    } else {
      out += m;
    }
  }
  return out;
}

/**
 * Looks up a localized UI string from PanelConfig.translations, falling back to fallback.
 */
export function translateUI(
  translations: Record<string, string> | undefined,
  key: string,
  fallback: string,
): string {
  const val = translations?.[key];
  return typeof val === 'string' && val.length > 0 ? val : fallback;
}

export async function copyTextToClipboard(text: string): Promise<boolean> {
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fall through to execCommand fallback
    }
  }
  if (typeof document === 'undefined') return false;
  try {
    const area = document.createElement('textarea');
    area.value = text;
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(area);
    return ok;
  } catch {
    return false;
  }
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function isSafeLinkUrl(raw: string): boolean {
  const trimmed = raw.trim().toLowerCase();
  return (
    trimmed.startsWith('http://') ||
    trimmed.startsWith('https://') ||
    trimmed.startsWith('mailto:') ||
    trimmed.startsWith('/') ||
    trimmed.startsWith('#')
  );
}

/**
 * Renders Markdown to strictly XSS-safe HTML by escaping all raw HTML first.
 */
export function renderSafeMarkdown(markdown: string): string {
  if (!markdown) return '';
  const lines = markdown.replace(/\r\n/g, '\n').split('\n');
  const out: string[] = [];
  let inCode = false;
  let inList: 'ul' | 'ol' | null = null;

  const closeList = () => {
    if (inList) {
      out.push(`</${inList}>`);
      inList = null;
    }
  };

  const inline = (raw: string): string => {
    let s = escapeHtml(raw);
    s = s.replace(/`([^`]+)`/g, '<code>$1</code>');
    s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
    s = s.replace(/__([^_]+)__/g, '<strong>$1</strong>');
    s = s.replace(/\*([^*]+)\*/g, '<em>$1</em>');
    s = s.replace(/_([^_]+)_/g, '<em>$1</em>');
    s = s.replace(/~~([^~]+)~~/g, '<del>$1</del>');
    s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_m, label: string, url: string) => {
      const decodedUrl = url.replace(/&amp;/g, '&');
      if (!isSafeLinkUrl(decodedUrl)) return label;
      return `<a href="${escapeHtml(decodedUrl)}" target="_blank" rel="noopener noreferrer">${label}</a>`;
    });
    return s;
  };

  for (const line of lines) {
    if (line.trimStart().startsWith('```')) {
      closeList();
      if (!inCode) {
        inCode = true;
        out.push('<pre><code>');
      } else {
        inCode = false;
        out.push('</code></pre>');
      }
      continue;
    }
    if (inCode) {
      out.push(`${escapeHtml(line)}\n`);
      continue;
    }

    const heading = /^(#{1,6})\s+(.*)$/.exec(line);
    if (heading) {
      closeList();
      const lvl = heading[1].length;
      out.push(`<h${lvl}>${inline(heading[2])}</h${lvl}>`);
      continue;
    }

    const quote = /^>\s?(.*)$/.exec(line);
    if (quote) {
      closeList();
      out.push(`<blockquote>${inline(quote[1])}</blockquote>`);
      continue;
    }

    const ul = /^\s*[-*+]\s+(.*)$/.exec(line);
    if (ul) {
      if (inList !== 'ul') {
        closeList();
        inList = 'ul';
        out.push('<ul>');
      }
      out.push(`<li>${inline(ul[1])}</li>`);
      continue;
    }

    const ol = /^\s*\d+\.\s+(.*)$/.exec(line);
    if (ol) {
      if (inList !== 'ol') {
        closeList();
        inList = 'ol';
        out.push('<ol>');
      }
      out.push(`<li>${inline(ol[1])}</li>`);
      continue;
    }

    if (!line.trim()) {
      closeList();
      continue;
    }

    closeList();
    out.push(`<p>${inline(line)}</p>`);
  }

  closeList();
  if (inCode) out.push('</code></pre>');
  return out.join('');
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function isImageUrl(src: string): boolean {
  const lower = src.toLowerCase();
  return (
    lower.startsWith('data:image/') ||
    lower.startsWith('blob:') ||
    /\.(png|jpe?g|gif|webp|avif|svg)(\?.*)?$/.test(lower) ||
    lower.includes('/_uploads/preview/')
  );
}
