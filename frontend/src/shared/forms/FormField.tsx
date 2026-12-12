import type { ReactNode } from "react";

type Props = {
  label: string;
  children: ReactNode;
  error?: string;
  hint?: string;
  hintId?: string;
};

export function FormField({ label, children, error, hint, hintId }: Props) {
  const field = (
    <label className="flex flex-col gap-2">
      <span className="field-label">{label}</span>
      {children}
      {error ? <span className="field-error">{error}</span> : null}
    </label>
  );

  if (!hint) return field;

  return (
    <div className="flex flex-col gap-1.5">
      {field}
      <p id={hintId} className="text-meta m-0">
        {hint}
      </p>
    </div>
  );
}
