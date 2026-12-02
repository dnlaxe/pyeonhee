import { useEffect, useRef, useState } from "react";

type Props = {
  value: string;
  label?: string;
};

let lastMessage = "";

export function CopyButton({ value, label }: Props) {
  const [status, setStatus] = useState("");
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
    };
  }, []);

  function report(ok: boolean) {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
    }
    let message = ok ? "Copied" : "Copy failed";
    if (message === lastMessage) {
      message += "\u00A0";
    }
    lastMessage = message;
    setStatus(message);
    timerRef.current = window.setTimeout(() => {
      setStatus("");
      timerRef.current = null;
    }, 2000);
  }

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(value);
      report(true);
    } catch {
      report(false);
    }
  }

  return (
    <span className="inline-flex items-center gap-2">
      <button
        type="button"
        className="btn-copy"
        onClick={() => {
          void handleCopy();
        }}
      >
        Copy
        {label ? <span className="sr-only"> {label}</span> : null}
      </button>
      <span role="status" className="text-meta">
        {status}
      </span>
    </span>
  );
}
