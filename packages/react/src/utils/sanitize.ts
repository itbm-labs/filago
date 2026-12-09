/**
 * Defence-in-depth client-side HTML sanitizer complementing Go's server-side schema.SanitizeHTML.
 * Works safely in both browser and SSR/Node environments with zero external dependencies.
 */
export function sanitizeHtml(input: string): string {
  if (!input) return '';
  let out = input;

  // Strip dangerous executable/embedded tags along with their bodies.
  out = out.replace(
    /<\s*(script|iframe|object|embed|applet|style|link|meta|base|form|svg|math)[^>]*>[\s\S]*?<\s*\/\s*\1\s*>/gi,
    '',
  );
  // Strip self-closing or unclosed dangerous tags.
  out = out.replace(
    /<\s*\/?\s*(script|iframe|object|embed|applet|style|link|meta|base|form|input|textarea|select|button)\b[^>]*>/gi,
    '',
  );
  // Strip inline event handlers (on*=...).
  out = out.replace(/\s+on[a-z0-9_-]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, '');
  // Neutralise javascript:, vbscript:, and data:text/html URLs in href/src/action/formaction.
  out = out.replace(
    /(\s(?:href|src|xlink:href|action|formaction)\s*=\s*)(["']?)\s*(?:javascript|vbscript|data\s*:\s*text\/html)[^"'\s>]*\2/gi,
    '$1$2#$2',
  );
  // Strip CSS expression() / url(javascript:...) inside style attributes.
  out = out.replace(
    /\sstyle\s*=\s*(?:"[^"]*(?:expression\s*\(|javascript:|behavior\s*:|@import)[^"]*"|'[^']*(?:expression\s*\(|javascript:|behavior\s*:|@import)[^']*')/gi,
    '',
  );

  return out;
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
