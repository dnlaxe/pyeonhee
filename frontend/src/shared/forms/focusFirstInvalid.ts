export function focusFirstInvalid(form: HTMLFormElement | null): void {
  if (!form) return;
  requestAnimationFrame(() => {
    const first = form.querySelector<HTMLElement>(
      '[aria-invalid="true"]:not(:disabled)',
    );
    first?.focus();
  });
}
