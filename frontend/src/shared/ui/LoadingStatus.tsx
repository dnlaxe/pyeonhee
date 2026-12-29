type Props = {
  label: string;
  extraClass?: string;
};

export function LoadingStatus({ label, extraClass }: Props) {
  const classes = ["flex items-center gap-2.5", extraClass ?? ""]
    .filter(Boolean)
    .join(" ");

  return (
    <div className={classes} role="status" aria-live="polite">
      <progress className="loading-spinner shrink-0" aria-hidden="true" />
      <span className="text-intro">{label}</span>
    </div>
  );
}
