const ALLOWED_TAGS: Record<string, readonly string[]> = {
  p: [],
  br: [],
  hr: [],
  strong: [],
  b: [],
  em: [],
  i: [],
  u: [],
  s: [],
  del: [],
  mark: [],
  sub: [],
  sup: [],
  code: ['class'],
  pre: ['class'],
  blockquote: [],
  ul: [],
  ol: ['start'],
  li: [],
  h1: [],
  h2: [],
  h3: [],
  h4: [],
  h5: [],
  h6: [],
  a: ['href', 'title', 'target', 'rel'],
  img: ['src', 'alt', 'title', 'width', 'height'],
  table: [],
  thead: [],
  tbody: [],
  tr: [],
  th: ['colspan', 'rowspan'],
  td: ['colspan', 'rowspan'],
  span: ['data-merge-tag'],
  div: ['data-block-type'],
};

const VOID_TAGS = new Set(['br', 'hr', 'img']);

/** Browsers write <strike> for the strikethrough command. The server accepts only <s>. */
const TAG_ALIASES: Record<string, string> = { strike: 's' };

const DROPPED_CONTENT =
  /<!--[\s\S]*?-->|<(script|style|iframe|object|embed|svg|math|template|noscript)\b[\s\S]*?<\/\1\s*>/gi;
const TAG = /<(\/?)([a-z][a-z0-9-]*)((?:"[^"]*"|'[^']*'|[^'"<>])*)>/gi;
const ATTRIBUTE = /([a-z][a-z0-9-]*)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s"']+))?/gi;

/**
 * True for http, https, mailto, tel, and sms links, root-relative paths, and fragments. The
 * text can have HTML entities, so other relative URLs are not accepted: "java&#115;cript:"
 * looks like one.
 */
export function isSafeUrl(raw: string): boolean {
  return /^(https?:|mailto:|tel:|sms:|\/(?!\/)|#)/i.test(raw.trim());
}

function escapeText(text: string): string {
  return text.replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function safeAttributes(tag: string, raw: string): string {
  const attrs = new Map<string, string>();
  for (const [, rawName, rawValue = ''] of raw.matchAll(ATTRIBUTE)) {
    const name = rawName.toLowerCase();
    const value = rawValue.replace(/^(["'])([\s\S]*)\1$/, '$2');
    if (attrs.has(name) || !ALLOWED_TAGS[tag].includes(name)) continue;
    if ((name === 'href' || name === 'src') && !isSafeUrl(value)) continue;
    if (name === 'target' && value !== '_blank' && value !== '_self') continue;
    attrs.set(name, value);
  }
  if (attrs.get('target') === '_blank') attrs.set('rel', 'noopener noreferrer');
  return Array.from(
    attrs,
    ([name, value]) => ` ${name}="${escapeText(value).replace(/"/g, '&quot;')}"`,
  ).join('');
}

/**
 * Defence-in-depth client-side HTML sanitizer. It keeps the same tags and attributes as
 * schema.SanitizeHTML on the server. The output contains only tags that this function
 * writes itself, so malformed input cannot pass through. It does not need a DOM, so the
 * result is the same during server-side rendering.
 */
export function sanitizeHtml(input: string): string {
  if (!input) return '';
  const source = input.replace(DROPPED_CONTENT, '');
  const open: string[] = [];
  let out = '';
  let last = 0;

  for (const match of source.matchAll(TAG)) {
    out += escapeText(source.slice(last, match.index));
    last = match.index + match[0].length;

    const name = match[2].toLowerCase();
    const tag = TAG_ALIASES[name] ?? name;
    if (!Object.hasOwn(ALLOWED_TAGS, tag)) continue;
    if (VOID_TAGS.has(tag)) {
      if (!match[1]) out += `<${tag}${safeAttributes(tag, match[3])}>`;
    } else if (!match[1]) {
      open.push(tag);
      out += `<${tag}${safeAttributes(tag, match[3])}>`;
    } else if (open.includes(tag)) {
      let closed: string | undefined;
      do {
        closed = open.pop();
        out += `</${closed}>`;
      } while (closed !== tag);
    }
  }
  out += escapeText(source.slice(last));
  return out + open.reverse().map((tag) => `</${tag}>`).join('');
}

/**
 * Filters schema field `extra_attributes` to safe React HTML attributes
 * (data-*, aria-*, title, id, className/class, role, tabIndex, inputMode, autoComplete, spellCheck)
 * so untrusted or accidental attributes never inject event handlers or dangerouslySetInnerHTML.
 */
export function safeExtraAttributes(
  raw: unknown,
): { className?: string; attrs: Record<string, string | number | boolean> } {
  const attrs: Record<string, string | number | boolean> = {};
  let className: string | undefined;
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
    return { attrs };
  }
  for (const [key, val] of Object.entries(raw as Record<string, unknown>)) {
    if (val === undefined || val === null) continue;
    const lower = key.toLowerCase();
    if (lower === 'class' || lower === 'classname') {
      className = String(val);
      continue;
    }
    if (lower.startsWith('data-') || lower.startsWith('aria-')) {
      attrs[key] = String(val);
      continue;
    }
    switch (lower) {
      case 'title':
      case 'role':
      case 'name':
      case 'dir':
      case 'lang':
        attrs[lower] = String(val);
        break;
      case 'autocomplete':
        attrs.autoComplete = String(val);
        break;
      case 'inputmode':
        attrs.inputMode = String(val);
        break;
      case 'spellcheck':
        attrs.spellCheck = val === true || String(val) === 'true';
        break;
      case 'tabindex': {
        const n = Number(val);
        if (Number.isFinite(n)) attrs.tabIndex = n;
        break;
      }
    }
  }
  return { className, attrs };
}
