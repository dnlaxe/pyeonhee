import { useLocation } from "react-router";
import { Button } from "../ui/Button";
import { Container } from "./Container";

const HIDDEN_PREFIXES = ["/post", "/pay", "/report"];

export function ShareCta() {
  const { pathname } = useLocation();
  if (
    HIDDEN_PREFIXES.some(
      (prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`),
    )
  ) {
    return null;
  }

  return (
    <div className="surface-bg mt-auto">
      <Container extraClass="pt-6 pb-6 sm:pb-8">
        <div className="cta-banner flex flex-col items-start justify-between gap-6 px-6 py-8 sm:flex-row sm:items-center md:px-10 md:py-10">
          <div className="min-w-0 max-w-xl">
            <p className="heading-cta m-0">Have something to share?</p>
            <p className="text-intro text-cta-sub m-0 mt-2">
              Post work, an item for sale, or a service in about a minute.
            </p>
          </div>
          <Button variant="secondary" to="/post" extraClass="shrink-0">
            Post something
          </Button>
        </div>
      </Container>
    </div>
  );
}
