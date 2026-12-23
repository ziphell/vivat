import { Fragment, type ReactNode } from 'react';

/**
 * A deliberately small markdown reader: paragraphs, headings, lists, blockquotes,
 * fenced code and inline code / bold / italic / links. Everything is rendered as
 * React nodes — no HTML strings, no dangerouslySetInnerHTML.
 */

function inline(text: string, keyBase: string): ReactNode[] {
  const out: ReactNode[] = [];
  const re = /(`[^`\n]+`|\*\*[^*\n]+\*\*|\*[^*\n]+\*|\[[^\]\n]+\]\([^)\s]+\))/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let i = 0;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const tok = m[0];
    const key = `${keyBase}-${i++}`;
    if (tok.startsWith('`')) {
      out.push(<code key={key}>{tok.slice(1, -1)}</code>);
    } else if (tok.startsWith('**')) {
      out.push(<strong key={key}>{inline(tok.slice(2, -2), key)}</strong>);
    } else if (tok.startsWith('*')) {
      out.push(<em key={key}>{inline(tok.slice(1, -1), key)}</em>);
    } else {
      const mm = /^\[([^\]]+)\]\(([^)]+)\)$/.exec(tok);
      if (mm) {
        const href = /^(https?:|mailto:|\/)/i.test(mm[2]) ? mm[2] : undefined;
        out.push(href ? <a key={key} href={href} target="_blank" rel="noreferrer">{mm[1]}</a> : <Fragment key={key}>{mm[1]}</Fragment>);
      } else {
        out.push(tok);
      }
    }
    last = m.index + tok.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

function renderTextBlock(text: string, keyPrefix: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  const lines = text.replace(/\r\n/g, '\n').split('\n');
  let para: string[] = [];
  let list: { ordered: boolean; items: string[] } | null = null;
  let quote: string[] = [];
  let n = 0;

  const flushPara = () => {
    if (!para.length) return;
    nodes.push(<p key={`${keyPrefix}-p-${n++}`}>{inline(para.join('\n'), `${keyPrefix}-p-${n}`)}</p>);
    para = [];
  };
  const flushList = () => {
    if (!list) return;
    const items = list.items.map((it, idx) => <li key={idx}>{inline(it, `${keyPrefix}-li-${n}-${idx}`)}</li>);
    nodes.push(list.ordered ? <ol key={`${keyPrefix}-ol-${n++}`}>{items}</ol> : <ul key={`${keyPrefix}-ul-${n++}`}>{items}</ul>);
    list = null;
  };
  const flushQuote = () => {
    if (!quote.length) return;
    nodes.push(<blockquote key={`${keyPrefix}-q-${n++}`}>{inline(quote.join('\n'), `${keyPrefix}-q-${n}`)}</blockquote>);
    quote = [];
  };
  const flushAll = () => {
    flushPara();
    flushList();
    flushQuote();
  };

  for (const raw of lines) {
    const line = raw;
    const heading = /^(#{1,4})\s+(.*)$/.exec(line);
    const bullet = /^\s*[-*+]\s+(.*)$/.exec(line);
    const ordered = /^\s*(\d+)[.)]\s+(.*)$/.exec(line);
    const quoted = /^\s*>\s?(.*)$/.exec(line);
    if (/^\s*$/.test(line)) {
      flushAll();
      continue;
    }
    if (heading) {
      flushAll();
      const level = heading[1].length;
      const content = inline(heading[2], `${keyPrefix}-h-${n}`);
      const key = `${keyPrefix}-h-${n++}`;
      if (level <= 2) nodes.push(<h4 key={key}>{content}</h4>);
      else if (level === 3) nodes.push(<h4 key={key}>{content}</h4>);
      else nodes.push(<h5 key={key}>{content}</h5>);
      continue;
    }
    if (bullet) {
      flushPara();
      flushQuote();
      if (list && list.ordered) flushList();
      if (!list) list = { ordered: false, items: [] };
      list.items.push(bullet[1]);
      continue;
    }
    if (ordered) {
      flushPara();
      flushQuote();
      if (list && !list.ordered) flushList();
      if (!list) list = { ordered: true, items: [] };
      list.items.push(ordered[2]);
      continue;
    }
    if (quoted) {
      flushPara();
      flushList();
      quote.push(quoted[1]);
      continue;
    }
    if (list && /^\s+/.test(line)) {
      // continuation line of the previous list item
      list.items[list.items.length - 1] += '\n' + line.trim();
      continue;
    }
    flushList();
    flushQuote();
    para.push(line);
  }
  flushAll();
  return nodes;
}

export function Markdown({ text }: { text: string }) {
  const parts = String(text ?? '').replace(/\r\n/g, '\n').split(/```/);
  const blocks: ReactNode[] = [];
  parts.forEach((part, i) => {
    if (i % 2 === 1) {
      const nl = part.indexOf('\n');
      const code = nl >= 0 ? part.slice(nl + 1) : part;
      blocks.push(
        <pre className="prose-code" key={`code-${i}`}>
          <code>{code.replace(/\n$/, '')}</code>
        </pre>,
      );
      return;
    }
    if (!part.trim()) return;
    blocks.push(<Fragment key={`txt-${i}`}>{renderTextBlock(part, `b${i}`)}</Fragment>);
  });
  return <div className="prose">{blocks}</div>;
}
