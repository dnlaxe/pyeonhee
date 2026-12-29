package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
	"github.com/dnlaxe/pyeonhee/backend/internal/spamcheck"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

type fakeSpamChecker struct {
	result spamcheck.Result
	err    error
	calls  int
	gotIn  spamcheck.Input
}

func (f *fakeSpamChecker) Check(_ context.Context, input spamcheck.Input) (spamcheck.Result, error) {
	f.calls++
	f.gotIn = input
	return f.result, f.err
}

func postCheckout(t *testing.T, st *fakeStore, photos PhotoStore, body string) *httptest.ResponseRecorder {
	t.Helper()
	a := mustNewApp(t, Config{Store: st, Photos: photos, Payments: payment.Mock{}, PinsEnabled: true})
	req := httptest.NewRequest(http.MethodPost, "/api/payments/checkout", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.checkout(rec, req)
	return rec
}

func TestCheckoutSavesOrder(t *testing.T) {
	t.Parallel()
	st := &fakeStore{job: storedJob(store.StatusPending, "")}
	rec := postCheckout(t, st, nil, `{"kind":"work","id":"JOB1"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
	}
	var resp checkoutResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.OrderID == "" || resp.Amount != workPinPriceKRW {
		t.Fatalf("resp = %+v", resp)
	}

	if st.orderJobID != store.WorkPK("JOB1") || st.orderPrevID != "" || st.orderAmount != workPinPriceKRW {
		t.Fatalf("SetOrder(%q, %q, _, %d)", st.orderJobID, st.orderPrevID, st.orderAmount)
	}
	if st.orderID != resp.OrderID {
		t.Fatalf("saved orderId %q, returned %q", st.orderID, resp.OrderID)
	}
}

func TestCheckoutRetryReplacesPendingOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		st     *fakeStore
		body   string
		wantPK string
	}{
		{
			name:   "job",
			st:     &fakeStore{job: storedJob(store.StatusPending, "ORDER1")},
			body:   `{"kind":"work","id":"JOB1"}`,
			wantPK: store.WorkPK("JOB1"),
		},
		{
			name:   "market",
			st:     &fakeStore{market: &store.ForSaleItem{ID: "M1", Pinned: true, Status: store.StatusPending, OrderID: "ORDER1", Amount: forSalePinPriceKRW}},
			body:   `{"kind":"for-sale","id":"M1"}`,
			wantPK: store.ForSalePK("M1"),
		},
		{
			name:   "service",
			st:     &fakeStore{service: &store.ServiceItem{ID: "S1", Pinned: true, Status: store.StatusPending, OrderID: "ORDER1", Amount: servicePinPriceKRW}},
			body:   `{"kind":"service","id":"S1"}`,
			wantPK: store.ServicePK("S1"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCheckout(t, tt.st, nil, tt.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
			}
			var resp checkoutResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if resp.OrderID == "" || resp.OrderID == "ORDER1" {
				t.Fatalf("expected new orderId, got %q", resp.OrderID)
			}
			if tt.st.orderJobID != tt.wantPK || tt.st.orderPrevID != "ORDER1" || tt.st.orderID != resp.OrderID {
				t.Fatalf("SetOrder(%q, %q, %q), want pk=%q prev=ORDER1 order=%q",
					tt.st.orderJobID, tt.st.orderPrevID, tt.st.orderID, tt.wantPK, resp.OrderID)
			}
		})
	}
}

func TestCheckoutMultipleRetriesAndConfirmFlow(t *testing.T) {
	t.Parallel()
	st := &fakeStore{job: storedJob(store.StatusPending, "")}

	decodeOrder := func(rec *httptest.ResponseRecorder) checkoutResponse {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("checkout status = %d body = %q", rec.Code, rec.Body.String())
		}
		var resp checkoutResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}
	confirmBody := func(orderID, paymentKey string, amount int64) string {
		return fmt.Sprintf(`{"kind":"work","id":"JOB1","orderId":%q,"paymentKey":%q,"amount":%d}`, orderID, paymentKey, amount)
	}

	// 1st checkout -> declined confirm
	order1 := decodeOrder(postCheckout(t, st, nil, `{"kind":"work","id":"JOB1"}`))
	if rec := postConfirm(t, st, nil, confirmBody(order1.OrderID, "declined_1", order1.Amount)); rec.Code != http.StatusPaymentRequired {
		t.Fatalf("decline status = %d, want 402", rec.Code)
	}

	// 1st retry -> 2nd retry (e.g. cancelled)
	order2 := decodeOrder(postCheckout(t, st, nil, `{"kind":"work","id":"JOB1"}`))
	if order2.OrderID == order1.OrderID || st.orderPrevID != order1.OrderID {
		t.Fatalf("retry 1: order2=%q prev=%q, want != %q and prev=%q", order2.OrderID, st.orderPrevID, order1.OrderID, order1.OrderID)
	}
	order3 := decodeOrder(postCheckout(t, st, nil, `{"kind":"work","id":"JOB1"}`))
	if order3.OrderID == order2.OrderID || order3.OrderID == order1.OrderID || st.orderPrevID != order2.OrderID {
		t.Fatalf("retry 2: order3=%q prev=%q", order3.OrderID, st.orderPrevID)
	}

	// Stale orders are rejected before publish
	for _, stale := range []checkoutResponse{order1, order2} {
		if rec := postConfirm(t, st, nil, confirmBody(stale.OrderID, "mock_stale", stale.Amount)); rec.Code != http.StatusBadRequest {
			t.Fatalf("stale confirm (%q) status = %d, want 400", stale.OrderID, rec.Code)
		}
	}

	// Latest order succeeds and publishes
	if rec := postConfirm(t, st, nil, confirmBody(order3.OrderID, "mock_ok", order3.Amount)); rec.Code != http.StatusOK {
		t.Fatalf("confirm order3 status = %d body = %q", rec.Code, rec.Body.String())
	}
	if !st.published || st.job.Status != store.StatusPublished {
		t.Fatalf("expected published job, got published=%v status=%q", st.published, st.job.Status)
	}

	// Post-publish: retry blocked, winning confirm idempotent, stale confirm conflicted
	if rec := postCheckout(t, st, nil, `{"kind":"work","id":"JOB1"}`); rec.Code != http.StatusConflict {
		t.Fatalf("post-publish checkout status = %d, want 409", rec.Code)
	}
	if rec := postConfirm(t, st, nil, confirmBody(order3.OrderID, "mock_ok", order3.Amount)); rec.Code != http.StatusOK {
		t.Fatalf("repeat confirm order3 status = %d, want 200", rec.Code)
	}
	if rec := postConfirm(t, st, nil, confirmBody(order1.OrderID, "mock_stale", order1.Amount)); rec.Code != http.StatusConflict {
		t.Fatalf("post-publish stale confirm status = %d, want 409", rec.Code)
	}
}

func TestCheckoutVerifiesPhotos(t *testing.T) {
	t.Parallel()
	jobWithLogo := storedJob(store.StatusPending, "")
	jobWithLogo.Logo = "media/logo.png"

	photos := &fakePhotoStore{}
	st := &fakeStore{job: jobWithLogo}
	rec := postCheckout(t, st, photos, `{"kind":"work","id":"JOB1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
	}
	if !slices.Equal(photos.checked, []string{"media/logo.png"}) {
		t.Fatalf("checked = %v", photos.checked)
	}

	badPhotos := &fakePhotoStore{checkErr: photo.ErrBadPhoto}
	st2 := &fakeStore{job: jobWithLogo}
	rec2 := postCheckout(t, st2, badPhotos, `{"kind":"work","id":"JOB1"}`)
	if rec2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422, body = %q", rec2.Code, rec2.Body.String())
	}
	if st2.orderID != "" {
		t.Fatalf("SetOrder should not run when photo is missing, got %q", st2.orderID)
	}
}

func TestCheckoutRejects(t *testing.T) {
	t.Parallel()
	expired := storedJob(store.StatusPending, "")
	expired.TTL = time.Now().Add(-time.Minute).Unix()
	tests := []struct {
		name     string
		job      *store.WorkItem
		body     string
		orderErr error
		status   int
	}{
		{"missing id", storedJob(store.StatusPending, ""), `{}`, nil, http.StatusBadRequest},
		{"client sends amount", storedJob(store.StatusPending, ""), `{"kind":"work","id":"JOB1","amount":100}`, nil, http.StatusBadRequest},
		{"job missing", nil, `{"kind":"work","id":"JOB1"}`, nil, http.StatusNotFound},
		{"unpinned listing does not require payment", &store.WorkItem{ID: "JOB1", Status: store.StatusPending}, `{"kind":"work","id":"JOB1"}`, nil, http.StatusBadRequest},
		{"expired ttl", expired, `{"kind":"work","id":"JOB1"}`, nil, http.StatusGone},
		{"job already published", storedJob(store.StatusPublished, "ORDER1"), `{"kind":"work","id":"JOB1"}`, nil, http.StatusConflict},
		{"job not pending on update", storedJob(store.StatusPending, ""), `{"kind":"work","id":"JOB1"}`, store.ErrNotPending, http.StatusConflict},
		{"database error", storedJob(store.StatusPending, ""), `{"kind":"work","id":"JOB1"}`, errors.New("dynamo down"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStore{job: tt.job, orderErr: tt.orderErr}
			rec := postCheckout(t, st, nil, tt.body)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d, body = %q", rec.Code, tt.status, rec.Body.String())
			}
			if tt.orderErr == nil && st.orderID != "" {
				t.Fatalf("SetOrder should not run on rejected checkout, got %q", st.orderID)
			}
		})
	}
}

func storedJob(status store.Status, orderID string) *store.WorkItem {
	return &store.WorkItem{ID: "JOB1", Pinned: true, Status: status, OrderID: orderID, Amount: workPinPriceKRW}
}

func postConfirm(t *testing.T, st *fakeStore, photos PhotoStore, body string) *httptest.ResponseRecorder {
	t.Helper()
	a := mustNewApp(t, Config{Store: st, Photos: photos, Payments: payment.Mock{}, Mail: mail.Nop{}, PinsEnabled: true})
	req := httptest.NewRequest(http.MethodPost, "/api/payments/confirm", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.confirmPayment(rec, req)
	return rec
}

const goodConfirm = `{"kind":"work","id":"JOB1","orderId":"ORDER1","paymentKey":"mock_abc","amount":5000}`

func TestConfirmPublishesByKind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		st             *fakeStore
		body           string
		wantDur        time.Duration
		wantLink       string
		wantManagePath string
	}{
		{
			name:           "job lasts 60 days",
			st:             &fakeStore{job: &store.WorkItem{ID: "JOB1", Title: "Dev", PosterEmail: "j@example.com", Pinned: true, Status: store.StatusPending, OrderID: "ORDER1", Amount: workPinPriceKRW}},
			body:           goodConfirm,
			wantDur:        store.WorkListingDuration,
			wantLink:       "https://pyeonhee.com/work/JOB1",
			wantManagePath: "/manage/work/JOB1",
		},
		{
			name:           "market lasts 14 days",
			st:             &fakeStore{market: &store.ForSaleItem{ID: "M1", Title: "Desk", PosterEmail: "m@example.com", Pinned: true, Status: store.StatusPending, OrderID: "ORDER1", Amount: forSalePinPriceKRW}},
			body:           `{"kind":"for-sale","id":"M1","orderId":"ORDER1","paymentKey":"mock_abc","amount":5000}`,
			wantDur:        store.ForSaleListingDuration,
			wantLink:       "https://pyeonhee.com/for-sale/M1",
			wantManagePath: "/manage/for-sale/M1",
		},
		{
			name:           "service lasts 180 days",
			st:             &fakeStore{service: &store.ServiceItem{ID: "S1", Company: "Clinic", PosterEmail: "s@example.com", Pinned: true, Status: store.StatusPending, OrderID: "ORDER1", Amount: servicePinPriceKRW}},
			body:           `{"kind":"service","id":"S1","orderId":"ORDER1","paymentKey":"mock_abc","amount":5000}`,
			wantDur:        store.ServiceListingDuration,
			wantLink:       "https://pyeonhee.com/services/S1",
			wantManagePath: "/manage/service/S1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mailer := &fakeMail{}
			a := mustNewApp(t, Config{Store: tt.st, Payments: payment.Mock{}, Mail: mailer, SiteURL: "https://pyeonhee.com/", PinsEnabled: true})
			before := time.Now()
			req := httptest.NewRequest(http.MethodPost, "/api/payments/confirm", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			a.confirmPayment(rec, req)
			after := time.Now()

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
			}
			if !tt.st.published || tt.st.publishedKey != "mock_abc" {
				t.Fatalf("published=%v paymentKey=%q", tt.st.published, tt.st.publishedKey)
			}
			exp := tt.st.publishedExpiry
			minExp, maxExp := before.Add(tt.wantDur).Unix(), after.Add(tt.wantDur).Unix()
			if exp.ExpiresAt < minExp || exp.ExpiresAt > maxExp {
				t.Fatalf("ExpiresAt = %d, want in [%d, %d]", exp.ExpiresAt, minExp, maxExp)
			}
			if exp.PinnedUntil != exp.ExpiresAt || exp.TTL != exp.ExpiresAt {
				t.Fatalf("publishedExpiry = %+v, want PinnedUntil and TTL equal to ExpiresAt", exp)
			}
			if mailer.publishedLink != tt.wantLink {
				t.Fatalf("publishedLink = %q, want %q", mailer.publishedLink, tt.wantLink)
			}
			assertManageLinkMatchesHash(t, mailer.publishedManageLink, tt.wantManagePath, exp.ManageTokenHash)
		})
	}
}

func TestConfirmPromotesPhotos(t *testing.T) {
	t.Parallel()
	job := storedJob(store.StatusPending, "ORDER1")
	job.Logo = "media/logo.png"
	st := &fakeStore{job: job}
	photos := &fakePhotoStore{}

	rec := postConfirm(t, st, photos, goodConfirm)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
	}
	if !slices.Equal(photos.promoted, []string{"media/logo.png"}) {
		t.Fatalf("promoted = %v", photos.promoted)
	}
	if !slices.Equal(photos.promotedRetentions, []photo.Retention{photo.Retention60d}) {
		t.Fatalf("promotedRetentions = %v, want [60d]", photos.promotedRetentions)
	}
	if !st.published {
		t.Fatal("job not published")
	}
}

func TestConfirmRejectsBadPhotoOnPromote(t *testing.T) {
	t.Parallel()
	job := storedJob(store.StatusPending, "ORDER1")
	job.Logo = "media/logo.png"
	st := &fakeStore{job: job}
	photos := &fakePhotoStore{promoteErr: photo.ErrBadPhoto}

	rec := postConfirm(t, st, photos, goodConfirm)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d, body = %q", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}
	if st.published {
		t.Fatal("job published despite bad photo")
	}
}

func TestConfirmRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		job        *store.WorkItem
		body       string
		publishErr error
		status     int
	}{
		{"job missing", nil, goodConfirm, nil, http.StatusNotFound},
		{"no checkout yet", storedJob(store.StatusPending, ""), goodConfirm, nil, http.StatusBadRequest},
		{"old order id", storedJob(store.StatusPending, "ORDER2"), goodConfirm, nil, http.StatusBadRequest},
		{"tampered amount", storedJob(store.StatusPending, "ORDER1"),
			`{"kind":"work","id":"JOB1","orderId":"ORDER1","paymentKey":"mock_abc","amount":100}`, nil, http.StatusBadRequest},
		{"declined", storedJob(store.StatusPending, "ORDER1"),
			`{"kind":"work","id":"JOB1","orderId":"ORDER1","paymentKey":"real_abc","amount":5000}`, nil, http.StatusPaymentRequired},
		{"published by other order", storedJob(store.StatusPublished, "ORDER2"), goodConfirm, nil, http.StatusConflict},
		{"retry replaced order before publish", storedJob(store.StatusPending, "ORDER1"), goodConfirm, store.ErrNotPending, http.StatusConflict},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStore{job: tt.job, publishErr: tt.publishErr}
			rec := postConfirm(t, st, nil, tt.body)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d, body = %q", rec.Code, tt.status, rec.Body.String())
			}
			if st.published {
				t.Fatal("job published on a rejected confirm")
			}
		})
	}
}

type fakeMail struct {
	mail.Nop
	publishedTo         string
	publishedLink       string
	publishedManageLink string
	publishedCalls      int
	publishedErr        error
	contactTo           string
	contactReplyTo      string
	contactTitle        string
	contactLink         string
	contactMessage      string
	contactCalls        int
	contactErr          error
}

func (f *fakeMail) SendPublished(_ context.Context, to, _, link, manageLink string) error {
	f.publishedTo = to
	f.publishedLink = link
	f.publishedManageLink = manageLink
	f.publishedCalls++
	return f.publishedErr
}

func (f *fakeMail) SendContact(_ context.Context, to, replyTo, title, link, message string) error {
	f.contactTo = to
	f.contactReplyTo = replyTo
	f.contactTitle = title
	f.contactLink = link
	f.contactMessage = message
	f.contactCalls++
	return f.contactErr
}

func TestConfirmServiceSendsReceiptToPosterEmail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		posterEmail string
		contact     string
		wantTo      string
	}{
		{"messenger-only service uses posterEmail", "owner@example.com", "", "owner@example.com"},
		{"prefers posterEmail over public contact", "owner@example.com", "public@example.com", "owner@example.com"},
		{"legacy service falls back to contact", "", "legacy@example.com", "legacy@example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStore{service: &store.ServiceItem{
				ID:          "S1",
				Company:     "Seoul Dental",
				PosterEmail: tt.posterEmail,
				Contact:     tt.contact,
				Status:      store.StatusPending,
				OrderID:     "ORDER1",
				Amount:      servicePinPriceKRW,
			}}
			mailer := &fakeMail{}
			a := mustNewApp(t, Config{Store: st, Payments: payment.Mock{}, Mail: mailer, PinsEnabled: true})

			body := `{"kind":"service","id":"S1","orderId":"ORDER1","paymentKey":"mock_abc","amount":5000}`
			req := httptest.NewRequest(http.MethodPost, "/api/payments/confirm", strings.NewReader(body))
			rec := httptest.NewRecorder()
			a.confirmPayment(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
			}
			if mailer.publishedTo != tt.wantTo {
				t.Fatalf("SendPublished to = %q, want %q", mailer.publishedTo, tt.wantTo)
			}
		})
	}
}

func postPublish(t *testing.T, st *fakeStore, photos PhotoStore, body string) *httptest.ResponseRecorder {
	t.Helper()
	a := mustNewApp(t, Config{Store: st, Photos: photos})
	req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)
	return rec
}

func TestPublishFreeByKind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		st             *fakeStore
		body           string
		wantTo         string
		wantDur        time.Duration
		wantLink       string
		wantManagePath string
	}{
		{
			name:           "job lasts 60 days",
			st:             &fakeStore{job: &store.WorkItem{ID: "JOB1", Title: "Dev", PosterEmail: "job@example.com", Status: store.StatusPending}},
			body:           `{"kind":"work","id":"JOB1"}`,
			wantTo:         "job@example.com",
			wantDur:        store.WorkListingDuration,
			wantLink:       "https://pyeonhee.com/work/JOB1",
			wantManagePath: "/manage/work/JOB1",
		},
		{
			name:           "market lasts 14 days",
			st:             &fakeStore{market: &store.ForSaleItem{ID: "M1", Title: "Desk", PosterEmail: "market@example.com", Status: store.StatusPending}},
			body:           `{"kind":"for-sale","id":"M1"}`,
			wantTo:         "market@example.com",
			wantDur:        store.ForSaleListingDuration,
			wantLink:       "https://pyeonhee.com/for-sale/M1",
			wantManagePath: "/manage/for-sale/M1",
		},
		{
			name:           "service lasts 180 days",
			st:             &fakeStore{service: &store.ServiceItem{ID: "S1", Company: "Clinic", PosterEmail: "svc@example.com", Status: store.StatusPending}},
			body:           `{"kind":"service","id":"S1"}`,
			wantTo:         "svc@example.com",
			wantDur:        store.ServiceListingDuration,
			wantLink:       "https://pyeonhee.com/services/S1",
			wantManagePath: "/manage/service/S1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mailer := &fakeMail{}
			a := mustNewApp(t, Config{Store: tt.st, Mail: mailer, SiteURL: "https://pyeonhee.com/"})
			before := time.Now()
			req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			a.NewRouter().ServeHTTP(rec, req)
			after := time.Now()

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"status":"published"`) {
				t.Fatalf("body = %q, want published status", rec.Body.String())
			}
			if !tt.st.published {
				t.Fatal("expected listing to be published")
			}
			exp := tt.st.publishedExpiry
			minExp, maxExp := before.Add(tt.wantDur).Unix(), after.Add(tt.wantDur).Unix()
			if exp.ExpiresAt < minExp || exp.ExpiresAt > maxExp {
				t.Fatalf("ExpiresAt = %d, want in [%d, %d]", exp.ExpiresAt, minExp, maxExp)
			}
			if exp.PinnedUntil != 0 || exp.TTL != exp.ExpiresAt {
				t.Fatalf("publishedExpiry = %+v, want PinnedUntil=0 and TTL=ExpiresAt", exp)
			}
			if mailer.publishedTo != tt.wantTo || mailer.publishedLink != tt.wantLink {
				t.Fatalf("mail to=%q link=%q, want to=%q link=%q", mailer.publishedTo, mailer.publishedLink, tt.wantTo, tt.wantLink)
			}
			assertManageLinkMatchesHash(t, mailer.publishedManageLink, tt.wantManagePath, exp.ManageTokenHash)
		})
	}
}

func TestPublishFreeChecksAndPromotesPhotos(t *testing.T) {
	t.Parallel()
	t.Run("missing photo returns 422 without promoting or publishing", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "JOB1", Logo: "media/logo.png", Status: store.StatusPending}}
		photos := &fakePhotoStore{checkErr: photo.ErrBadPhoto}

		rec := postPublish(t, st, photos, `{"kind":"work","id":"JOB1"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422, body = %q", rec.Code, rec.Body.String())
		}
		if len(photos.promoted) > 0 || st.published {
			t.Fatalf("should not promote or publish when photo is missing: promoted=%v published=%v", photos.promoted, st.published)
		}
	})

	t.Run("checks and promotes each kind with matching retention", func(t *testing.T) {
		tests := []struct {
			name           string
			st             *fakeStore
			body           string
			wantPhotos     []string
			wantRetentions []photo.Retention
		}{
			{
				name:           "for-sale 14d",
				st:             &fakeStore{market: &store.ForSaleItem{ID: "M1", Images: []string{"media/a.jpg", "media/b.jpg"}, Status: store.StatusPending}},
				body:           `{"kind":"for-sale","id":"M1"}`,
				wantPhotos:     []string{"media/a.jpg", "media/b.jpg"},
				wantRetentions: []photo.Retention{photo.Retention14d, photo.Retention14d},
			},
			{
				name:           "work 60d",
				st:             &fakeStore{job: &store.WorkItem{ID: "JOB1", Logo: "media/logo.png", Status: store.StatusPending}},
				body:           `{"kind":"work","id":"JOB1"}`,
				wantPhotos:     []string{"media/logo.png"},
				wantRetentions: []photo.Retention{photo.Retention60d},
			},
			{
				name:           "service 180d",
				st:             &fakeStore{service: &store.ServiceItem{ID: "S1", Logo: "media/svc.png", Status: store.StatusPending}},
				body:           `{"kind":"service","id":"S1"}`,
				wantPhotos:     []string{"media/svc.png"},
				wantRetentions: []photo.Retention{photo.Retention180d},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				photos := &fakePhotoStore{}
				rec := postPublish(t, tt.st, photos, tt.body)
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
				}
				if !slices.Equal(photos.checked, tt.wantPhotos) {
					t.Fatalf("checked = %v, want %v", photos.checked, tt.wantPhotos)
				}
				if !slices.Equal(photos.promoted, tt.wantPhotos) {
					t.Fatalf("promoted = %v, want %v", photos.promoted, tt.wantPhotos)
				}
				if !slices.Equal(photos.promotedRetentions, tt.wantRetentions) {
					t.Fatalf("promotedRetentions = %v, want %v", photos.promotedRetentions, tt.wantRetentions)
				}
				if !tt.st.published {
					t.Fatal("expected listing to be published")
				}
			})
		}
	})
}

func TestPublishFreeRejects(t *testing.T) {
	t.Parallel()
	expired := &store.WorkItem{ID: "JOB1", Status: store.StatusPending, TTL: time.Now().Add(-time.Minute).Unix()}
	tests := []struct {
		name       string
		job        *store.WorkItem
		body       string
		publishErr error
		status     int
	}{
		{"missing id", &store.WorkItem{ID: "JOB1", Status: store.StatusPending}, `{"kind":"work"}`, nil, http.StatusBadRequest},
		{"unknown kind", &store.WorkItem{ID: "JOB1", Status: store.StatusPending}, `{"kind":"other","id":"JOB1"}`, nil, http.StatusBadRequest},
		{"unknown field", &store.WorkItem{ID: "JOB1", Status: store.StatusPending}, `{"kind":"work","id":"JOB1","pinned":false}`, nil, http.StatusBadRequest},
		{"not found", nil, `{"kind":"work","id":"JOB1"}`, nil, http.StatusNotFound},
		{"pinned listing requires payment", storedJob(store.StatusPending, ""), `{"kind":"work","id":"JOB1"}`, nil, http.StatusPaymentRequired},
		{"expired ttl", expired, `{"kind":"work","id":"JOB1"}`, nil, http.StatusGone},
		{"publish race conflict", &store.WorkItem{ID: "JOB1", Status: store.StatusPending}, `{"kind":"work","id":"JOB1"}`, store.ErrNotPending, http.StatusConflict},
		{"database error", &store.WorkItem{ID: "JOB1", Status: store.StatusPending}, `{"kind":"work","id":"JOB1"}`, errors.New("dynamo down"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStore{job: tt.job, publishErr: tt.publishErr}
			rec := postPublish(t, st, nil, tt.body)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d, body = %q", rec.Code, tt.status, rec.Body.String())
			}
			if st.published {
				t.Fatal("listing published on rejected request")
			}
		})
	}
}

func TestPaymentsDisabledWhenPinsDisabled(t *testing.T) {
	t.Parallel()
	t.Run("checkout returns 403", func(t *testing.T) {
		st := &fakeStore{job: storedJob(store.StatusPending, "")}
		a := mustNewApp(t, Config{Store: st, Payments: payment.Mock{}, Mail: mail.Nop{}, PinsEnabled: false})
		req := httptest.NewRequest(http.MethodPost, "/api/payments/checkout", strings.NewReader(`{"kind":"work","id":"JOB1"}`))
		rec := httptest.NewRecorder()
		a.checkout(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403, body = %q", rec.Code, rec.Body.String())
		}
		if st.orderID != "" {
			t.Fatalf("SetOrder should not run when pins are disabled, got %q", st.orderID)
		}
	})

	t.Run("confirm returns 403", func(t *testing.T) {
		st := &fakeStore{job: storedJob(store.StatusPending, "ORDER1")}
		a := mustNewApp(t, Config{Store: st, Payments: payment.Mock{}, Mail: mail.Nop{}, PinsEnabled: false})
		req := httptest.NewRequest(http.MethodPost, "/api/payments/confirm", strings.NewReader(goodConfirm))
		rec := httptest.NewRecorder()
		a.confirmPayment(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403, body = %q", rec.Code, rec.Body.String())
		}
		if st.published {
			t.Fatal("listing should not publish when pins are disabled")
		}
	})
}

func assertManageLinkMatchesHash(t *testing.T, manageLink, wantPath, gotHash string) {
	t.Helper()
	u, err := url.Parse(manageLink)
	if err != nil {
		t.Fatalf("parse manageLink %q: %v", manageLink, err)
	}
	if u.Scheme != "https" || u.Host != "pyeonhee.com" || u.Path != wantPath {
		t.Fatalf("manageLink = %q, want https://pyeonhee.com%s?token=...", manageLink, wantPath)
	}
	token := u.Query().Get("token")
	if token == "" {
		t.Fatalf("manageLink %q missing token query param", manageLink)
	}
	if gotHash == "" || gotHash == token {
		t.Fatalf("ManageTokenHash = %q, want non-empty hash distinct from raw token %q", gotHash, token)
	}
	if wantHash := hashManageToken(token); gotHash != wantHash {
		t.Fatalf("ManageTokenHash = %q, want sha256(%q) = %q", gotHash, token, wantHash)
	}
}

func TestPublishRetryDoesNotOverwriteTokenOrResendEmail(t *testing.T) {
	t.Parallel()
	t.Run("paid confirm retry", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "JOB1", Pinned: true, Status: store.StatusPublished, OrderID: "ORDER1", ManageTokenHash: "existing-hash"}}
		mailer := &fakeMail{}
		a := mustNewApp(t, Config{Store: st, Payments: payment.Mock{}, Mail: mailer, SiteURL: "https://pyeonhee.com", PinsEnabled: true})

		req := httptest.NewRequest(http.MethodPost, "/api/payments/confirm", strings.NewReader(`{"kind":"work","id":"JOB1","orderId":"ORDER1","paymentKey":"mock_abc","amount":5000}`))
		rec := httptest.NewRecorder()
		a.confirmPayment(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
		}
		if st.job.ManageTokenHash != "existing-hash" || st.published || mailer.publishedCalls != 0 {
			t.Fatalf("hash=%q published=%v calls=%d, want unchanged", st.job.ManageTokenHash, st.published, mailer.publishedCalls)
		}
	})

	t.Run("free publish retry", func(t *testing.T) {
		st := &fakeStore{job: &store.WorkItem{ID: "JOB1", PosterEmail: "job@example.com", Status: store.StatusPublished, ManageTokenHash: "existing-hash"}}
		mailer := &fakeMail{}
		a := mustNewApp(t, Config{Store: st, Mail: mailer, SiteURL: "https://pyeonhee.com"})

		req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(`{"kind":"work","id":"JOB1"}`))
		rec := httptest.NewRecorder()
		a.publishListing(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
		}
		if st.job.ManageTokenHash != "existing-hash" || st.published || mailer.publishedCalls != 0 {
			t.Fatalf("hash=%q published=%v calls=%d, want unchanged", st.job.ManageTokenHash, st.published, mailer.publishedCalls)
		}
	})
}

func TestPublishEmailFailureLogsWithoutSecretsOrPII(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	st := &fakeStore{job: &store.WorkItem{
		ID:          "JOB1",
		Title:       "Go Engineer",
		PosterEmail: "private-poster@example.com",
		Status:      store.StatusPending,
	}}
	mailer := &fakeMail{publishedErr: errors.New("ses throttled")}
	a := mustNewApp(t, Config{
		Store:   st,
		Mail:    mailer,
		Logger:  logger,
		SiteURL: "https://pyeonhee.com",
	})

	req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(`{"kind":"work","id":"JOB1"}`))
	rec := httptest.NewRecorder()
	a.publishListing(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	logged := buf.String()
	if !strings.Contains(logged, `"level":"ERROR"`) || !strings.Contains(logged, `"listing_id":"JOB1"`) || !strings.Contains(logged, "ses throttled") {
		t.Fatalf("expected structured email error log, got: %s", logged)
	}
	u, err := url.Parse(mailer.publishedManageLink)
	if err != nil {
		t.Fatalf("parse manageLink: %v", err)
	}
	token := u.Query().Get("token")
	if strings.Contains(logged, "private-poster@example.com") || (token != "" && strings.Contains(logged, token)) {
		t.Fatalf("log leaked email or manage token: %s", logged)
	}
}

func TestPublishFreeSpamCheck(t *testing.T) {
	t.Parallel()

	t.Run("forwards listing fields and validated photos without poster email", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name         string
			st           *fakeStore
			body         string
			checkImages  map[string]photo.Image
			wantKind     string
			wantContains []string
			wantImgCount int
		}{
			{
				name: "work",
				st: &fakeStore{job: &store.WorkItem{
					ID:          "W1",
					Title:       "Go Engineer",
					Location:    "Seoul",
					Description: "Build serverless Go APIs.",
					Logo:        "media/logo.png",
					PosterEmail: "secret-work@example.com",
					Status:      store.StatusPending,
				}},
				body:         `{"kind":"work","id":"W1"}`,
				checkImages:  map[string]photo.Image{"media/logo.png": {Format: "png", Bytes: []byte("png-data")}},
				wantKind:     string(store.EntityWork),
				wantContains: []string{"Go Engineer", "Seoul", "Build serverless Go APIs."},
				wantImgCount: 1,
			},
			{
				name: "for-sale",
				st: &fakeStore{market: &store.ForSaleItem{
					ID:          "M1",
					Title:       "Standing Desk",
					Location:    "Mapo-gu",
					Price:       "120,000 KRW",
					Description: "Clean IKEA desk.",
					Images:      []string{"media/a.jpg", "media/b.webp"},
					PosterEmail: "secret-sale@example.com",
					Status:      store.StatusPending,
				}},
				body: `{"kind":"for-sale","id":"M1"}`,
				checkImages: map[string]photo.Image{
					"media/a.jpg":  {Format: "jpeg", Bytes: []byte("jpg-data")},
					"media/b.webp": {Format: "webp", Bytes: []byte("webp-data")},
				},
				wantKind:     string(store.EntityForSale),
				wantContains: []string{"Standing Desk", "120,000 KRW", "Clean IKEA desk."},
				wantImgCount: 2,
			},
			{
				name: "service",
				st: &fakeStore{service: &store.ServiceItem{
					ID:          "S1",
					Company:     "Seoul Moving Co",
					Location:    "Gangnam",
					Blurb:       "English-friendly moving service.",
					Webpage:     "https://moving.example.com",
					Logo:        "media/svc.jpg",
					PosterEmail: "secret-svc@example.com",
					Status:      store.StatusPending,
				}},
				body:         `{"kind":"service","id":"S1"}`,
				checkImages:  map[string]photo.Image{"media/svc.jpg": {Format: "jpeg", Bytes: []byte("svc-jpg")}},
				wantKind:     string(store.EntityService),
				wantContains: []string{"Seoul Moving Co", "English-friendly moving service.", "https://moving.example.com"},
				wantImgCount: 1,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				spam := &fakeSpamChecker{result: spamcheck.Result{Decision: spamcheck.DecisionAllow, Confidence: 0.95}}
				photos := &fakePhotoStore{checkImages: tt.checkImages}
				a := mustNewApp(t, Config{Store: tt.st, Photos: photos, SpamCheck: spam})

				req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(tt.body))
				rec := httptest.NewRecorder()
				a.NewRouter().ServeHTTP(rec, req)

				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
				}
				if spam.calls != 1 {
					t.Fatalf("spam calls = %d, want 1", spam.calls)
				}
				if spam.gotIn.Kind != tt.wantKind {
					t.Fatalf("Kind = %q, want %q", spam.gotIn.Kind, tt.wantKind)
				}
				if len(spam.gotIn.Images) != tt.wantImgCount {
					t.Fatalf("Images len = %d, want %d", len(spam.gotIn.Images), tt.wantImgCount)
				}
				var joined strings.Builder
				for _, f := range spam.gotIn.Fields {
					joined.WriteString(f.Name + "=" + f.Value + "\n")
				}
				all := joined.String()
				for _, want := range tt.wantContains {
					if !strings.Contains(all, want) {
						t.Errorf("spamcheck fields missing %q:\n%s", want, all)
					}
				}
				if strings.Contains(all, "secret-") {
					t.Errorf("spamcheck fields leaked poster email:\n%s", all)
				}
			})
		}
	})

	t.Run("blocks spam before promoting photos or publishing", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{market: &store.ForSaleItem{
			ID:     "M1",
			Title:  "Buy crypto now",
			Images: []string{"media/a.jpg"},
			Status: store.StatusPending,
		}}
		photos := &fakePhotoStore{checkImages: map[string]photo.Image{"media/a.jpg": {Format: "jpeg", Bytes: []byte("jpg")}}}
		mailer := &fakeMail{}
		notifier := &fakeNotifier{}
		spam := &fakeSpamChecker{result: spamcheck.Result{Decision: spamcheck.DecisionBlock, Confidence: 0.99, Reason: "crypto scam"}}
		a := mustNewApp(t, Config{Store: st, Photos: photos, Mail: mailer, Notifier: notifier, SpamCheck: spam})

		req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(`{"kind":"for-sale","id":"M1"}`))
		rec := httptest.NewRecorder()
		a.NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422, body = %q", rec.Code, rec.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("expected JSON body, got %q: %v", rec.Body.String(), err)
		}
		if body["code"] != "spam_blocked" || body["message"] == "" {
			t.Fatalf("body = %+v, want code=spam_blocked and message", body)
		}
		if len(photos.promoted) > 0 || st.published || mailer.publishedTo != "" || notifier.spamCalls != 0 {
			t.Fatalf("blocked listing should not promote/publish/email/alert: promoted=%v published=%v mail=%q alerts=%d",
				photos.promoted, st.published, mailer.publishedTo, notifier.spamCalls)
		}
	})

	t.Run("allows review verdict and sends SNS spam alert", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{market: &store.ForSaleItem{ID: "M1", Title: "Bulk phones", Status: store.StatusPending}}
		notifier := &fakeNotifier{}
		spam := &fakeSpamChecker{result: spamcheck.Result{Decision: spamcheck.DecisionReview, Confidence: 0.65, Reason: "possible commercial spam"}}
		a := mustNewApp(t, Config{Store: st, Notifier: notifier, SpamCheck: spam, SiteURL: "https://pyeonhee.com"})

		req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(`{"kind":"for-sale","id":"M1"}`))
		rec := httptest.NewRecorder()
		a.NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !st.published {
			t.Fatalf("status = %d published = %v, want 200 and published", rec.Code, st.published)
		}
		if notifier.spamCalls != 1 {
			t.Fatalf("spam alerts = %d, want 1", notifier.spamCalls)
		}
		got := notifier.spamAlert
		if got.ListingKind != string(store.EntityForSale) || got.ListingID != "M1" || got.ListingTitle != "Bulk phones" ||
			got.ListingURL != "https://pyeonhee.com/for-sale/M1" || got.Decision != string(spamcheck.DecisionReview) ||
			got.Confidence != 0.65 || got.Reason != "possible commercial spam" || got.Err != "" {
			t.Fatalf("spamAlert = %+v", got)
		}
	})

	t.Run("fails open and sends SNS error alert when checker errors", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{job: &store.WorkItem{ID: "W1", Title: "Tutor", Status: store.StatusPending}}
		notifier := &fakeNotifier{}
		spam := &fakeSpamChecker{err: errors.New("bedrock timeout")}
		a := mustNewApp(t, Config{Store: st, Notifier: notifier, SpamCheck: spam, SiteURL: "https://pyeonhee.com"})

		req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(`{"kind":"work","id":"W1"}`))
		rec := httptest.NewRecorder()
		a.NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !st.published {
			t.Fatalf("status = %d published = %v, want 200 fail-open", rec.Code, st.published)
		}
		if notifier.spamCalls != 1 || notifier.spamAlert.Decision != "error" || !strings.Contains(notifier.spamAlert.Err, "bedrock timeout") {
			t.Fatalf("alerts=%d alert=%+v", notifier.spamCalls, notifier.spamAlert)
		}
	})

	t.Run("publish still succeeds if review SNS alert fails", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{job: &store.WorkItem{ID: "W1", Title: "Tutor", Status: store.StatusPending}}
		notifier := &fakeNotifier{err: errors.New("sns down")}
		spam := &fakeSpamChecker{result: spamcheck.Result{Decision: spamcheck.DecisionReview, Confidence: 0.6, Reason: "borderline"}}
		a := mustNewApp(t, Config{Store: st, Notifier: notifier, SpamCheck: spam})

		req := httptest.NewRequest(http.MethodPost, "/api/listings/publish", strings.NewReader(`{"kind":"work","id":"W1"}`))
		rec := httptest.NewRecorder()
		a.NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !st.published {
			t.Fatalf("status = %d published = %v, want 200", rec.Code, st.published)
		}
	})
}

func TestCheckoutSpamCheck(t *testing.T) {
	t.Parallel()

	t.Run("blocks spam before creating payment order", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{job: storedJob(store.StatusPending, "")}
		spam := &fakeSpamChecker{result: spamcheck.Result{Decision: spamcheck.DecisionBlock, Confidence: 0.98, Reason: "scam job"}}
		a := mustNewApp(t, Config{Store: st, Payments: payment.Mock{}, PinsEnabled: true, SpamCheck: spam})

		req := httptest.NewRequest(http.MethodPost, "/api/payments/checkout", strings.NewReader(`{"kind":"work","id":"JOB1"}`))
		rec := httptest.NewRecorder()
		a.checkout(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422, body = %q", rec.Code, rec.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["code"] != "spam_blocked" {
			t.Fatalf("body = %q, want code=spam_blocked", rec.Body.String())
		}
		if st.orderID != "" {
			t.Fatalf("SetOrder should not run when blocked, got %q", st.orderID)
		}
	})

	t.Run("allows review verdict and sends SNS spam alert", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{job: storedJob(store.StatusPending, "")}
		notifier := &fakeNotifier{}
		spam := &fakeSpamChecker{result: spamcheck.Result{Decision: spamcheck.DecisionReview, Confidence: 0.6, Reason: "suspicious"}}
		a := mustNewApp(t, Config{Store: st, Payments: payment.Mock{}, PinsEnabled: true, Notifier: notifier, SpamCheck: spam})

		req := httptest.NewRequest(http.MethodPost, "/api/payments/checkout", strings.NewReader(`{"kind":"work","id":"JOB1"}`))
		rec := httptest.NewRecorder()
		a.checkout(rec, req)

		if rec.Code != http.StatusOK || st.orderID == "" {
			t.Fatalf("status = %d orderID = %q, want 200 with order", rec.Code, st.orderID)
		}
		if notifier.spamCalls != 1 || notifier.spamAlert.Decision != string(spamcheck.DecisionReview) {
			t.Fatalf("alerts=%d alert=%+v", notifier.spamCalls, notifier.spamAlert)
		}
	})

	t.Run("fails open and sends SNS error alert when checker errors", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{job: storedJob(store.StatusPending, "")}
		notifier := &fakeNotifier{}
		spam := &fakeSpamChecker{err: errors.New("bedrock 503")}
		a := mustNewApp(t, Config{Store: st, Payments: payment.Mock{}, PinsEnabled: true, Notifier: notifier, SpamCheck: spam})

		req := httptest.NewRequest(http.MethodPost, "/api/payments/checkout", strings.NewReader(`{"kind":"work","id":"JOB1"}`))
		rec := httptest.NewRecorder()
		a.checkout(rec, req)

		if rec.Code != http.StatusOK || st.orderID == "" {
			t.Fatalf("status = %d orderID = %q, want 200 fail-open", rec.Code, st.orderID)
		}
		if notifier.spamCalls != 1 || notifier.spamAlert.Decision != "error" || !strings.Contains(notifier.spamAlert.Err, "bedrock 503") {
			t.Fatalf("alerts=%d alert=%+v", notifier.spamCalls, notifier.spamAlert)
		}
	})
}
