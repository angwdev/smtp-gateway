// One address or pattern per line; commas work too.
export function parsePatterns(text: string): string[] {
  return text.split(/[\n,]/).map((s) => s.trim()).filter((s) => s.length > 0);
}
