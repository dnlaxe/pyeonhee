import { FormField } from "../../shared";
import { formRules } from "../../config";

type Props = {
  label: string;
  durationLabel: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  controlsId?: string;
};

export function PinField({
  label,
  durationLabel,
  checked,
  onChange,
  controlsId,
}: Props) {
  return (
    <FormField label="Pinned:">
      <span className="field-checkbox-label inline-flex items-center gap-2">
        <input
          type="checkbox"
          name="pinned"
          checked={checked}
          onChange={(e) => onChange(e.target.checked)}
          aria-expanded={controlsId ? checked : undefined}
          aria-controls={checked ? controlsId : undefined}
          className="field-checkbox"
        />
        {label} for {durationLabel} ({formRules.payment.pinFeeLabel})
      </span>
    </FormField>
  );
}
