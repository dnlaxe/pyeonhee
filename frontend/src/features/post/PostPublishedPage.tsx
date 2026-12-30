import { Navigate, useParams } from "react-router";
import { Button, Container, usePageMeta } from "../../shared";

const liveCopy = {
  work: { label: "work post", path: "/work" },
  "for-sale": { label: "item", path: "/for-sale" },
  service: { label: "service", path: "/services" },
} as const;

export function PostPublishedPage() {
  const { kind, id } = useParams<{ kind?: string; id?: string }>();
  usePageMeta({ title: "Your post is live", noIndex: true });
  if (!id || (kind !== "work" && kind !== "for-sale" && kind !== "service")) {
    return <Navigate to="/post" replace />;
  }

  const { label, path } = liveCopy[kind];

  return (
    <main>
      <article className="py-8 pb-20 md:py-10">
        <Container narrow extraClass="flex flex-col gap-4">
          <h1 className="heading-page m-0">Your post is live</h1>
          <p className="text-intro m-0">
            Your {label} has been published. We also sent a confirmation email
            with a link to your post and a private link to take it down anytime.
          </p>
          <div>
            <Button to={`${path}/${id}`}>View your {label}</Button>
          </div>
        </Container>
      </article>
    </main>
  );
}
