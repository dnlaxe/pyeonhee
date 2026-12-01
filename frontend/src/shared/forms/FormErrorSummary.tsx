type Props = {
  count: number;
};

export function FormErrorSummary({ count }: Props) {
  const text =
    count === 0
      ? ""
      : count === 1
        ? "1 field still needs a fix."
        : `${count} fields still need a fix.`;

  return (
    <p
      role="status"
      aria-live="polite"
      className={count === 0 ? "sr-only" : "field-error m-0"}
    >
      {text}
    </p>
  );
}
