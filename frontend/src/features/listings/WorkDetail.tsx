import { Link, Navigate, useParams } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Container,
  ListingLogo,
  Prose,
  TagList,
  formatTimeSince,
  ErrorMessage,
  PinIcon,
  usePageMeta,
} from "../../shared";
import { ContactForm } from "./ContactForm";
import { workDetailQueryOptions } from "./queries";
import { DetailSkeleton } from "./DetailSkeleton";
import { withLocationTag } from "./tags";
import { SimilarPosts } from "../feed";

export function WorkDetail() {
  const { id } = useParams<{ id: string }>();

  const queryClient = useQueryClient();

  const {
    data: work,
    isPending,
    error,
    refetch,
  } = useQuery(workDetailQueryOptions(queryClient, id));

  usePageMeta({
    title: work?.title,
    description: work
      ? [work.location, work.description].filter(Boolean).join(" — ")
      : undefined,
    canonicalPath: id ? `/work/${id}` : undefined,
    noIndex: Boolean(error),
  });

  if (isPending) {
    return <DetailSkeleton kind="work" />;
  }

  if (error) {
    return (
      <main>
        <ErrorMessage
          error={error}
          variant="page"
          onRetry={() => {
            void refetch();
          }}
        />
      </main>
    );
  }

  if (!work) {
    return <Navigate to="/work" replace />;
  }

  const paragraphs = work.description.split("\n").filter(Boolean);

  return (
    <main>
      <article className="pt-5 pb-20 md:pt-7">
        <Container narrow>
          <div className="mb-5 flex items-start gap-5">
            <ListingLogo src={work.logo} />
            <div className="min-w-0 flex-1">
              <h1 className="heading-page m-0">
                {work.pinned ? (
                  <span className="pin-detail" aria-label="Pinned">
                    <PinIcon />
                  </span>
                ) : null}
                {work.title}
              </h1>
              <p className="text-meta m-0 mt-2">
                {formatTimeSince(work.createdAt)}
              </p>
              <TagList
                tags={withLocationTag(work.location, work.tags)}
                extraClass="mt-3"
              />
            </div>
          </div>
          <Prose paragraphs={paragraphs} />
          <ContactForm
            key={work.id}
            actionLabel="Apply"
            extraClass="mt-8"
            email={work.email}
            kind="work"
            id={work.id}
          />
          <p className="m-0 mt-4">
            <Link to={`/report/work/${work.id}`} className="link-muted">
              Report this post
            </Link>
          </p>
        </Container>
      </article>
      <SimilarPosts kind="work" excludeId={work.id} />
    </main>
  );
}
