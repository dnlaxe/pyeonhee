export function withLocationTag(
  location: string | undefined,
  tags: readonly string[],
): string[] {
  const trimmed = location?.trim() ?? "";
  if (trimmed === "") return [...tags];
  return [trimmed, ...tags.filter((tag) => tag !== trimmed)];
}
