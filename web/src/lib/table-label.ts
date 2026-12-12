/** Splits "Bàn 3" at its last whitespace into prefix "Bàn" and suffix "3"; null when it has no such split. */
function splitName(name: string): { prefix: string; suffix: string } | null {
  const trimmed = name.trim();
  const at = trimmed.search(/\s\S+$/);
  if (at <= 0) return null;
  return { prefix: trimmed.slice(0, at).trimEnd(), suffix: trimmed.slice(at).trim() };
}

/**
 * The kitchen ticket's Table label. Two or more names sharing one prefix
 * collapse to "Bàn 3, 4"; anything else is joined unchanged with ", ".
 */
export function compactTableLabel(names: string[]): string {
  if (names.length < 2) return names.join(", ");
  const parts = names.map(splitName);
  const first = parts[0];
  if (!first || first.prefix === "" || !parts.every((p) => p !== null && p.prefix === first.prefix)) {
    return names.join(", ");
  }
  return `${first.prefix} ${parts.map((p) => p!.suffix).join(", ")}`;
}
