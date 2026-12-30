import { useEffect } from "react";
import { useLocation } from "react-router";

function shouldPreserveScroll(state: unknown): boolean {
  return (
    typeof state === "object" &&
    state !== null &&
    "preserveScroll" in state &&
    state.preserveScroll === true
  );
}

export function ScrollToTop() {
  const { pathname, state } = useLocation();

  useEffect(() => {
    if (shouldPreserveScroll(state)) return;
    window.scrollTo(0, 0);
  }, [pathname, state]);

  return null;
}
