import { Link, Navigate, useParams } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Container,
  CopyButton,
  ListingLogo,
  Prose,
  TagList,
  formatTimeSince,
  ErrorMessage,
  usePageMeta,
} from "../../shared";
import { serviceDetailQueryOptions } from "./queries";
import { DetailSkeleton } from "./DetailSkeleton";
import { withLocationTag } from "./tags";
import { SimilarPosts } from "../feed";
import {
  formatInstagram,
  formatKakaoTalk,
  formatWhatsApp,
  safeHttpUrl,
} from "./serviceContacts";

export function ServiceDetail() {
  const { id } = useParams<{ id: string }>();

  const queryClient = useQueryClient();

  const {
    data: service,
    isPending,
    error,
    refetch,
  } = useQuery(serviceDetailQueryOptions(queryClient, id));

  usePageMeta({
    title: service?.company,
    description: service
      ? [service.location, service.blurb].filter(Boolean).join(" — ")
      : undefined,
    canonicalPath: id ? `/services/${id}` : undefined,
    noIndex: Boolean(error),
  });

  if (isPending) {
    return <DetailSkeleton kind="service" />;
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

  if (!service) {
    return <Navigate to="/services" replace />;
  }

  const paragraphs = service.blurb.split("\n").filter(Boolean);
  const detailTags = withLocationTag(service.location, service.tags);
  const webpage = safeHttpUrl(service.webpage);
  const kakaoTalk = formatKakaoTalk(service.kakaoTalk);
  const whatsApp = formatWhatsApp(service.whatsApp);
  const instagram = formatInstagram(service.instagram);

  return (
    <main>
      <article className="pt-5 pb-20 md:pt-7">
        <Container narrow>
          <div className="mb-5 flex items-start gap-5">
            <ListingLogo src={service.logo} />
            <div className="min-w-0 flex-1">
              <h1 className="heading-page m-0">{service.company}</h1>
              <p className="text-meta m-0 mt-2">
                {formatTimeSince(service.createdAt)}
              </p>
              <TagList tags={detailTags} extraClass="mt-3" />
            </div>
          </div>
          <Prose paragraphs={paragraphs} />
          <div className="text-intro mt-8 flex flex-col gap-2">
            {service.address ? (
              <p className="m-0 flex flex-wrap items-center gap-x-2 gap-y-1">
                <span>
                  <span className="text-emphasis">Address:</span>{" "}
                  {service.address}
                </span>
                <CopyButton value={service.address} label="address" />
              </p>
            ) : null}
            {webpage ? (
              <p className="m-0">
                <span className="text-emphasis">Website:</span>{" "}
                <a
                  href={webpage}
                  className="link-body"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {webpage}
                </a>
              </p>
            ) : null}
            {service.contact ? (
              <p className="m-0 flex flex-wrap items-center gap-x-2 gap-y-1">
                <span>
                  <span className="text-emphasis">Email:</span>{" "}
                  <a href={`mailto:${service.contact}`} className="link-body">
                    {service.contact}
                  </a>
                </span>
                <CopyButton value={service.contact} label="email" />
              </p>
            ) : null}
            {kakaoTalk ? (
              <p
                className={
                  kakaoTalk.kind === "id"
                    ? "m-0 flex flex-wrap items-center gap-x-2 gap-y-1"
                    : "m-0"
                }
              >
                {kakaoTalk.kind === "link" ? (
                  <>
                    <span className="text-emphasis">KakaoTalk:</span>{" "}
                    <a
                      href={kakaoTalk.href}
                      className="link-body"
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      {kakaoTalk.label}
                    </a>
                  </>
                ) : (
                  <>
                    <span>
                      <span className="text-emphasis">KakaoTalk:</span>{" "}
                      {kakaoTalk.value}
                    </span>
                    <CopyButton value={kakaoTalk.value} label="KakaoTalk ID" />
                  </>
                )}
              </p>
            ) : null}
            {whatsApp ? (
              <p className="m-0">
                <span className="text-emphasis">WhatsApp:</span>{" "}
                <a
                  href={whatsApp.href}
                  className="link-body"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {whatsApp.label}
                </a>
              </p>
            ) : null}
            {instagram ? (
              <p className="m-0">
                <span className="text-emphasis">Instagram:</span>{" "}
                <a
                  href={instagram.href}
                  className="link-body"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {instagram.label}
                </a>
              </p>
            ) : null}
          </div>
          <p className="m-0 mt-4">
            <Link to={`/report/service/${service.id}`} className="link-muted">
              Report this post
            </Link>
          </p>
        </Container>
      </article>
      <SimilarPosts kind="service" excludeId={service.id} />
    </main>
  );
}
