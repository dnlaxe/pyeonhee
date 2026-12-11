import { Navigate, useParams } from "react-router";
import { Container, FaqLink, PageHeader, useDocumentTitle } from "../../shared";
import { config, postCopy } from "../../config";
import { WorkPostForm } from "./WorkPostForm";
import { ForSalePostForm } from "./ForSalePostForm";
import { ServicePostForm } from "./ServicePostForm";

export function PostFormPage() {
  const { kind } = useParams();
  const postKind = config.postKinds.find((item) => item === kind);
  const kindInfo = postKind ? postCopy[postKind] : null;
  useDocumentTitle(kindInfo?.title);

  if (!kindInfo) {
    return <Navigate to="/post" replace />;
  }

  return (
    <main>
      <article className="py-8 pb-20 md:py-10">
        <Container narrow>
          <PageHeader
            backTo="/post"
            backLabel="back to post"
            title={kindInfo.title}
            intro={
              <>
                {kindInfo.privacy} See our <FaqLink>FAQs</FaqLink> for posting
                guidelines and safety tips.
              </>
            }
          />
          {kind === "work" ? (
            <WorkPostForm />
          ) : kind === "for-sale" ? (
            <ForSalePostForm />
          ) : (
            <ServicePostForm />
          )}
        </Container>
      </article>
    </main>
  );
}
