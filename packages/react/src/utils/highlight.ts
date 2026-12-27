import { escapeHtml } from './helpers.js';

const KEYWORDS: Record<string, RegExp> = {
  css: /\b(display|color|background|border|margin|padding|grid|flex|position|width|height|font|var|calc|none|auto|solid|important)\b/g,
  go: /\b(package|import|func|return|type|struct|interface|var|const|if|else|for|range|switch|case|default|go|defer|chan|select|map|nil|true|false|error|string|int|int64|bool|any)\b/g,
  sql: /\b(SELECT|FROM|WHERE|INSERT|INTO|VALUES|UPDATE|SET|DELETE|CREATE|TABLE|ALTER|DROP|JOIN|LEFT|RIGHT|INNER|OUTER|ON|GROUP|BY|ORDER|LIMIT|OFFSET|AS|AND|OR|NOT|NULL|IN|IS|LIKE|ASC|DESC|DISTINCT|COUNT|SUM|AVG|MIN|MAX)\b/gi,
};
const SCRIPT_KEYWORDS =
  /\b(import|export|from|const|let|var|function|return|if|else|for|while|switch|case|break|continue|class|interface|type|extends|implements|new|async|await|try|catch|finally|throw|true|false|null|undefined)\b/g;

// These patterns match escaped HTML, so a quotation mark is &quot;.
const JSON_TOKENS =
  /(&quot;(?:\\.|[^&]|&(?!quot;))*&quot;)(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g;
const MARKUP_TOKENS =
  /(&lt;!--[\s\S]*?--&gt;)|(&lt;\/?[a-zA-Z0-9_-]+|\/?&gt;)|(&quot;[^&]*&quot;)/g;
const CODE_TOKENS =
  /(\/\/[^\n]*|\/\*[\s\S]*?\*\/)|(&quot;(?:\\.|[^&]|&(?!quot;))*&quot;|&#39;(?:\\.|[^&]|&(?!#39;))*&#39;|`[^`]*`)|(?<!&#)\b(\d+(?:\.\d+)?)\b/g;
/** In SQL, two hyphens start a comment. Other languages use them as an operator. */
const SQL_TOKENS = new RegExp(CODE_TOKENS.source.replace('(', '(--[^\\n]*|'), 'g');

export function isPlainText(language: string): boolean {
  return ['', 'plain', 'text'].includes(language.toLowerCase());
}

function token(kind: 'comment' | 'key' | 'keyword' | 'number' | 'string', html: string): string {
  return `<span class="fg-tok-${kind}">${html}</span>`;
}

/** Returns code as HTML with a span for each comment, keyword, string, and number. */
export function highlightCode(code: string, language: string): string {
  // The line break at the end gives the last line a height when it is empty.
  return `${highlightEscaped(escapeHtml(code), language.toLowerCase())}\n`;
}

function highlightEscaped(html: string, language: string): string {
  if (isPlainText(language)) return html;
  if (language === 'json') {
    return html.replace(JSON_TOKENS, (match, text, colon, keyword) => {
      if (text) return colon ? token('key', text) + colon : token('string', text);
      return token(keyword ? 'keyword' : 'number', match);
    });
  }
  if (language === 'html' || language === 'xml') {
    return html.replace(MARKUP_TOKENS, (match, comment, tag) =>
      token(comment ? 'comment' : tag ? 'keyword' : 'string', match),
    );
  }

  // Colour the keywords only between the other tokens, not in a string or comment.
  const keywords = KEYWORDS[language === 'golang' ? 'go' : language] ?? SCRIPT_KEYWORDS;
  const withKeywords = (text: string) => text.replace(keywords, (word) => token('keyword', word));
  let result = '';
  let position = 0;
  for (const match of html.matchAll(language === 'sql' ? SQL_TOKENS : CODE_TOKENS)) {
    const kind = match[1] ? 'comment' : match[2] ? 'string' : 'number';
    result += withKeywords(html.slice(position, match.index)) + token(kind, match[0]);
    position = match.index + match[0].length;
  }
  return result + withKeywords(html.slice(position));
}
