import { AppError } from "../../lib/httpError";
import { ErrorMessage, useDocumentTitle } from "../../shared";

const pageNotFoundError = new AppError("Page not found.", {
  tone: "neutral",
  title: "Page not found",
  detail: "This page doesn’t exist, or the link may be outdated.",
  status: 404,
});

export function NotFound() {
  useDocumentTitle("Page not found");

  return (
    <main>
      <ErrorMessage error={pageNotFoundError} variant="page" />
    </main>
  );
}
