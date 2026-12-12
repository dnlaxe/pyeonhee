const HIDDEN_TAGS: ReadonlySet<string> = new Set(["No Korean"]);

export function withLocationTag(
  location: string | undefined,
  tags: readonly string[],
): string[] {
  const visible = tags.filter((tag) => !HIDDEN_TAGS.has(tag));
  const trimmed = location?.trim() ?? "";
  if (trimmed === "") return visible;
  return [trimmed, ...visible.filter((tag) => tag !== trimmed)];
}
