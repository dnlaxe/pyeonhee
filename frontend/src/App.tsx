import { Route, Routes } from "react-router";
import { WorkDetail, ForSaleDetail, ServiceDetail } from "./features/listings";
import { ScrollToTop } from "./shared/layout/ScrollToTop";
import { Navbar } from "./shared/layout/Navbar";
import { ShareCta } from "./shared/layout/ShareCta";
import { Footer } from "./shared/layout/Footer";
import { PostFormPage, PostPage, PostPublishedPage } from "./features/post";
import { FaqPage } from "./features/faq";
import { NotFound } from "./features/not-found/NotFound";
import { FeedPage } from "./features/feed";
import { ReportPage } from "./features/report";
import { ManageListingPage } from "./features/manage/ManageListingPage";
import {
  PayFailPage,
  PayPage,
  PaySuccessPage,
} from "./features/payment/PayPage";

export function App() {
  return (
    <div className="flex min-h-screen flex-col">
      <ScrollToTop />
      <Navbar />
      <div className="flex flex-1 flex-col">
        <Routes>
          <Route path="/" element={<FeedPage />} />
          <Route path="work">
            <Route index element={<FeedPage routeKind="work" />} />
            <Route path=":id" element={<WorkDetail />} />
          </Route>
          <Route path="for-sale">
            <Route index element={<FeedPage routeKind="for-sale" />} />
            <Route path=":id" element={<ForSaleDetail />} />
          </Route>
          <Route path="services">
            <Route index element={<FeedPage routeKind="service" />} />
            <Route path=":id" element={<ServiceDetail />} />
          </Route>
          <Route path="/post" element={<PostPage />} />
          <Route path="/post/:kind" element={<PostFormPage />} />
          <Route
            path="/post/published/:kind/:id"
            element={<PostPublishedPage />}
          />
          <Route path="/pay" element={<PayPage />} />
          <Route path="/pay/success" element={<PaySuccessPage />} />
          <Route path="/pay/fail" element={<PayFailPage />} />
          <Route path="/pay/:kind/:id" element={<PayPage />} />
          <Route path="/faq" element={<FaqPage />} />
          <Route path="/report/:kind/:id" element={<ReportPage />} />
          <Route path="/manage/:kind/:id" element={<ManageListingPage />} />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </div>
      <ShareCta />
      <Footer />
    </div>
  );
}
