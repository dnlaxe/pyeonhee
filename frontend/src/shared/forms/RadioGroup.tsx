import type { ReactNode } from "react";

type Option = {
  value: string;
  label: ReactNode;
  description?: ReactNode;
};

type Props = {
  legend: string;
  name: string;
  options: readonly Option[];
  defaultValue?: string;
  error?: string;
};

export function RadioGroup({
  legend,
  name,
  options,
  defaultValue,
  error,
}: Props) {
  return (
    <fieldset className="field-fieldset m-0 flex flex-col gap-2 p-0">
      <legend className="field-label mb-2 p-0">{legend}</legend>
      <div className="flex flex-col gap-2.5">
        {options.map((opt) => (
          <label
            key={opt.value}
            className="field-radio-option flex items-start gap-2.5 [&_input]:shrink-0"
          >
            <input
              type="radio"
              name={name}
              value={opt.value}
              defaultChecked={opt.value === defaultValue}
              aria-invalid={Boolean(error)}
              required
            />
            <span className="flex flex-col gap-0.5">
              <span>{opt.label}</span>
              {opt.description ? (
                <span className="text-meta">{opt.description}</span>
              ) : null}
            </span>
          </label>
        ))}
      </div>
      {error ? <span className="field-error">{error}</span> : null}
    </fieldset>
  );
}
