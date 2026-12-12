import type { ReactNode } from "react";

type Props = {
  label: string;
  children: ReactNode;
  extraClass?: string;
  error?: string;
  hint?: string;
  hintId?: string;
};

export function FormField({
  label,
  children,
  extraClass,
  error,
  hint,
  hintId,
}: Props) {
  const field = (
    <label
      className={`flex flex-col gap-2${!hint && extraClass ? ` ${extraClass}` : ""}`}
    >
      <span className="field-label">{label}</span>
      {children}
      {error ? <span className="field-error">{error}</span> : null}
    </label>
  );

  if (!hint) return field;

  return (
    <div
      className={`flex flex-col gap-1.5${extraClass ? ` ${extraClass}` : ""}`}
    >
      {field}
      <p id={hintId} className="text-meta m-0">
        {hint}
      </p>
    </div>
  );
}
