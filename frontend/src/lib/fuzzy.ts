/**
 * Fuzzy match for the quick switcher: every character of
 * the query must appear in order in the text, ignoring case and accents.
 * Returns a score (higher is better) or null when it does not match. Matches
 * at the start of the text or of a word, and consecutive characters, score
 * higher.
 */
export function fuzzyScore(query: string, text: string): number | null {
  const q = fold(query.trim());
  if (q === "") return 0;
  const t = fold(text);
  let score = 0;
  let from = 0;
  let prev = -2;
  for (const ch of q) {
    if (ch === " ") continue;
    const i = t.indexOf(ch, from);
    if (i < 0) return null;
    if (i === 0) score += 3;
    else if (/[\s\-_.]/.test(t[i - 1]!)) score += 2;
    if (i === prev + 1) score += 2;
    score += 1;
    prev = i;
    from = i + 1;
  }
  return score - t.length * 0.01; // shorter names first on ties
}

function fold(s: string): string {
  return s
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase();
}

/** Items that match, best first; the original order when the query is empty. */
export function fuzzyFilter<T>(items: T[], query: string, text: (item: T) => string): T[] {
  return items
    .map((item, index) => ({ item, index, score: fuzzyScore(query, text(item)) }))
    .filter((x): x is { item: T; index: number; score: number } => x.score !== null)
    .sort((a, b) => b.score - a.score || a.index - b.index)
    .map((x) => x.item);
}
