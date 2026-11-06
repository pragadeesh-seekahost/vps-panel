import type { Article, Block } from "./types";

const stop = new Set([
  "a",
  "an",
  "the",
  "to",
  "of",
  "in",
  "on",
  "for",
  "and",
  "or",
  "my",
  "i",
  "how",
  "do",
  "can",
  "is",
  "it",
  "what",
  "with",
  "how's",
  "does",
  "me",
]);

function words(s: string): string[] {
  return s
    .toLowerCase()
    .replace(/[^a-z0-9.+#-]+/g, " ")
    .split(" ")
    .filter((w) => w && !stop.has(w));
}

function blockText(b: Block): string {
  if ("p" in b) return b.p;
  if ("h" in b) return b.h;
  if ("tip" in b) return b.tip;
  if ("warn" in b) return b.warn;
  if ("code" in b) return b.code;
  if ("steps" in b) return b.steps.join(" ");
  return b.list.join(" ");
}

interface Indexed {
  article: Article;
  title: string[];
  keys: string[];
  body: string[];
}

const cache = new WeakMap<Article[], Indexed[]>();

function index(articles: Article[]): Indexed[] {
  let idx = cache.get(articles);
  if (!idx) {
    idx = articles.map((a) => ({
      article: a,
      title: words(a.title),
      keys: words(a.keywords.join(" ") + " " + a.category),
      body: words(a.summary + " " + a.body.map(blockText).join(" ")),
    }));
    cache.set(articles, idx);
  }
  return idx;
}

/** score rates how well one typed word matches a list of words. */
function score(
  q: string,
  list: string[],
  exact: number,
  prefix: number,
): number {
  let best = 0;
  for (const w of list) {
    if (w === q) return exact;
    if (q.length >= 2 && w.startsWith(q)) best = Math.max(best, prefix);
    else if (q.length >= 4 && w.includes(q)) best = Math.max(best, prefix / 2);
  }
  return best;
}

/**
 * search ranks articles for what someone typed: title words count most,
 * then keywords, then the text. Every typed word must match somewhere.
 */
export function search(
  articles: Article[],
  query: string,
  limit = 6,
): Article[] {
  const qs = words(query);
  if (qs.length === 0) return [];
  const results: { a: Article; s: number }[] = [];
  for (const it of index(articles)) {
    let total = 0;
    let all = true;
    for (const q of qs) {
      const s = Math.max(
        score(q, it.title, 10, 7),
        score(q, it.keys, 6, 4),
        score(q, it.body, 2, 1),
      );
      if (s === 0) {
        all = false;
        break;
      }
      total += s;
    }
    if (all) results.push({ a: it.article, s: total });
  }
  results.sort((x, y) => y.s - x.s || x.a.title.localeCompare(y.a.title));
  return results.slice(0, limit).map((r) => r.a);
}
