package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type fakeDB struct {
	DynamoDB
	get       *dynamodb.GetItemInput
	item      map[string]types.AttributeValue
	put       *dynamodb.PutItemInput
	putErr    error
	scan      *dynamodb.ScanInput
	scans     []*dynamodb.ScanInput
	scanPages []*dynamodb.ScanOutput
	scanErr   error
	items     []map[string]types.AttributeValue
	update    *dynamodb.UpdateItemInput
	updateOut map[string]types.AttributeValue
	updateErr error
}

func (f *fakeDB) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	f.get = in
	return &dynamodb.GetItemOutput{Item: f.item}, nil
}

func (f *fakeDB) PutItem(_ context.Context, in *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	f.put = in
	return &dynamodb.PutItemOutput{}, f.putErr
}

func (f *fakeDB) Scan(_ context.Context, in *dynamodb.ScanInput, _ ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error) {
	f.scan = in
	f.scans = append(f.scans, in)
	if len(f.scanPages) > 0 {
		out := f.scanPages[0]
		f.scanPages = f.scanPages[1:]
		return out, nil
	}
	if f.scanErr != nil {
		return nil, f.scanErr
	}
	return &dynamodb.ScanOutput{Items: f.items}, nil
}

func (f *fakeDB) UpdateItem(_ context.Context, in *dynamodb.UpdateItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	f.update = in
	return &dynamodb.UpdateItemOutput{Attributes: f.updateOut}, f.updateErr
}

func str(av types.AttributeValue) string {
	switch v := av.(type) {
	case *types.AttributeValueMemberS:
		return v.Value
	case *types.AttributeValueMemberN:
		return v.Value
	}
	return ""
}

var exprTokenPattern = regexp.MustCompile(`[#:][A-Za-z0-9_]+`)

func resolveExpr(
	t *testing.T,
	expr *string,
	names map[string]string,
	values map[string]types.AttributeValue,
) string {
	t.Helper()
	if expr == nil {
		t.Fatal("expression is nil")
	}
	resolved := exprTokenPattern.ReplaceAllStringFunc(*expr, func(tok string) string {
		if strings.HasPrefix(tok, "#") {
			name, ok := names[tok]
			if !ok {
				t.Fatalf("unresolved attribute name %s in %q", tok, *expr)
			}
			return name
		}
		av, ok := values[tok]
		if !ok {
			t.Fatalf("unresolved attribute value %s in %q", tok, *expr)
		}
		switch v := av.(type) {
		case *types.AttributeValueMemberS:
			return fmt.Sprintf("%q", v.Value)
		case *types.AttributeValueMemberN:
			return v.Value
		case *types.AttributeValueMemberBOOL:
			return strconv.FormatBool(v.Value)
		default:
			t.Fatalf("unsupported attribute value type %T for %s", av, tok)
			return ""
		}
	})
	return strings.TrimSpace(resolved)
}

func mustNewStore(t *testing.T, db DynamoDB) *Store {
	t.Helper()
	st, err := New(Config{DB: db, Table: "t"})
	if err != nil {
		t.Fatalf("New() unexpected error: %v", err)
	}
	return st
}

func TestResolveExpr(t *testing.T) {
	t.Parallel()

	t.Run("resolves expression.Build output with S, N, and BOOL values", func(t *testing.T) {
		t.Parallel()
		update := expression.
			Set(expression.Name("status"), expression.Value(StatusPublished)).
			Set(expression.Name("amount"), expression.Value(int64(5000)))
		cond := expression.AttributeExists(expression.Name("PK")).
			And(expression.Name("pinned").Equal(expression.Value(true)))

		expr, err := expression.NewBuilder().
			WithUpdate(update).
			WithCondition(cond).
			Build()
		if err != nil {
			t.Fatalf("Build() unexpected error: %v", err)
		}

		gotUpdate := resolveExpr(t, expr.Update(), expr.Names(), expr.Values())
		wantUpdate := `SET status = "published", amount = 5000`
		if gotUpdate != wantUpdate {
			t.Fatalf("update = %q, want %q", gotUpdate, wantUpdate)
		}

		gotCond := resolveExpr(t, expr.Condition(), expr.Names(), expr.Values())
		wantCond := `(attribute_exists (PK)) AND (pinned = true)`
		if gotCond != wantCond {
			t.Fatalf("condition = %q, want %q", gotCond, wantCond)
		}
	})

	t.Run("handles multi-digit placeholders without prefix collisions", func(t *testing.T) {
		t.Parallel()
		raw := "#1 = :1 AND #10 = :10"
		names := map[string]string{
			"#1":  "first",
			"#10": "tenth",
		}
		values := map[string]types.AttributeValue{
			":1":  &types.AttributeValueMemberS{Value: "one"},
			":10": &types.AttributeValueMemberN{Value: "10"},
		}

		got := resolveExpr(t, &raw, names, values)
		want := `first = "one" AND tenth = 10`
		if got != want {
			t.Fatalf("resolved = %q, want %q", got, want)
		}
	})
}

func TestNew(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	tests := []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{"missing db", Config{Table: "jobs"}, ErrInvalidConfig},
		{"empty table", Config{DB: db}, ErrInvalidConfig},
		{"whitespace table", Config{DB: db, Table: "   "}, ErrInvalidConfig},
		{"valid", Config{DB: db, Table: " jobs "}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st, err := New(tt.cfg)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("New() err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			if st.table != "jobs" {
				t.Fatalf("table = %q, want %q", st.table, "jobs")
			}
		})
	}
}

func TestGetWork(t *testing.T) {
	t.Parallel()
	av, err := attributevalue.MarshalMap(WorkItem{ID: "JOB1", Status: StatusPending})
	if err != nil {
		t.Fatal(err)
	}
	db := &fakeDB{item: av}

	job, err := mustNewStore(t, db).GetWork(t.Context(), "JOB1")
	if err != nil {
		t.Fatal(err)
	}
	if job.ID != "JOB1" || job.Status != StatusPending {
		t.Fatalf("job = %+v", job)
	}
	if pk := str(db.get.Key["PK"]); pk != "WORK#JOB1" {
		t.Fatalf("PK = %q", pk)
	}
	if sk := str(db.get.Key["SK"]); sk != SortKeyMeta {
		t.Fatalf("SK = %q", sk)
	}
}

func TestGetWorkNotFound(t *testing.T) {
	t.Parallel()
	_, err := mustNewStore(t, &fakeDB{}).GetWork(t.Context(), "JOB1")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestListPublishedListings(t *testing.T) {
	t.Parallel()
	jobAV, err := attributevalue.MarshalMap(WorkItem{
		PK:         WorkPK("J1"),
		SK:         SortKeyMeta,
		EntityType: EntityWork,
		ID:         "J1",
		Title:      "Engineer",
		Status:     StatusPublished,
	})
	if err != nil {
		t.Fatal(err)
	}
	marketAV, err := attributevalue.MarshalMap(ForSaleItem{
		PK:         ForSalePK("M1"),
		SK:         SortKeyMeta,
		EntityType: EntityForSale,
		ID:         "M1",
		Title:      "Desk",
		Status:     StatusPublished,
	})
	if err != nil {
		t.Fatal(err)
	}
	serviceAV, err := attributevalue.MarshalMap(ServiceItem{
		PK:         ServicePK("S1"),
		SK:         SortKeyMeta,
		EntityType: EntityService,
		ID:         "S1",
		Company:    "Visa Help",
		Status:     StatusPublished,
	})
	if err != nil {
		t.Fatal(err)
	}
	unknownAV := map[string]types.AttributeValue{
		"PK":         &types.AttributeValueMemberS{Value: "OTHER#1"},
		"SK":         &types.AttributeValueMemberS{Value: SortKeyMeta},
		"entityType": &types.AttributeValueMemberS{Value: "other"},
		"status":     &types.AttributeValueMemberS{Value: string(StatusPublished)},
	}

	db := &fakeDB{items: []map[string]types.AttributeValue{jobAV, marketAV, serviceAV, unknownAV}}
	got, err := mustNewStore(t, db).ListPublishedListings(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	gotFilter := resolveExpr(t, db.scan.FilterExpression, db.scan.ExpressionAttributeNames, db.scan.ExpressionAttributeValues)
	wantFilter := `(SK = "META") AND (status = "published")`
	if gotFilter != wantFilter {
		t.Fatalf("FilterExpression = %q, want %q", gotFilter, wantFilter)
	}
	if len(got.Work) != 1 || got.Work[0].ID != "J1" {
		t.Fatalf("jobs = %+v", got.Work)
	}
	if len(got.ForSale) != 1 || got.ForSale[0].ID != "M1" {
		t.Fatalf("market = %+v", got.ForSale)
	}
	if len(got.Services) != 1 || got.Services[0].ID != "S1" {
		t.Fatalf("services = %+v", got.Services)
	}
}

func TestListPublishedListingsPagination(t *testing.T) {
	t.Parallel()
	jobAV, err := attributevalue.MarshalMap(WorkItem{
		PK:         WorkPK("J1"),
		SK:         SortKeyMeta,
		EntityType: EntityWork,
		ID:         "J1",
		Title:      "Engineer",
		Status:     StatusPublished,
	})
	if err != nil {
		t.Fatal(err)
	}
	marketAV, err := attributevalue.MarshalMap(ForSaleItem{
		PK:         ForSalePK("M1"),
		SK:         SortKeyMeta,
		EntityType: EntityForSale,
		ID:         "M1",
		Title:      "Desk",
		Status:     StatusPublished,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("collects items across multiple scan pages and forwards cursor", func(t *testing.T) {
		t.Parallel()
		cursor := metaKey(WorkPK("J1"))
		db := &fakeDB{
			scanPages: []*dynamodb.ScanOutput{
				{Items: []map[string]types.AttributeValue{jobAV}, LastEvaluatedKey: cursor},
				{Items: []map[string]types.AttributeValue{marketAV}},
			},
		}

		got, err := mustNewStore(t, db).ListPublishedListings(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(db.scans) != 2 {
			t.Fatalf("scan calls = %d, want 2", len(db.scans))
		}
		if db.scans[0].ExclusiveStartKey != nil {
			t.Fatalf("page 1 ExclusiveStartKey = %v, want nil", db.scans[0].ExclusiveStartKey)
		}
		if pk := str(db.scans[1].ExclusiveStartKey["PK"]); pk != WorkPK("J1") {
			t.Fatalf("page 2 ExclusiveStartKey PK = %q, want %q", pk, WorkPK("J1"))
		}
		if len(got.Work) != 1 || got.Work[0].ID != "J1" {
			t.Fatalf("jobs = %+v", got.Work)
		}
		if len(got.ForSale) != 1 || got.ForSale[0].ID != "M1" {
			t.Fatalf("market = %+v", got.ForSale)
		}
	})

	t.Run("propagates wrapped error on subsequent page", func(t *testing.T) {
		t.Parallel()
		want := errors.New("dynamo down")
		db := &fakeDB{
			scanPages: []*dynamodb.ScanOutput{
				{Items: []map[string]types.AttributeValue{jobAV}, LastEvaluatedKey: metaKey(WorkPK("J1"))},
			},
			scanErr: want,
		}

		_, err := mustNewStore(t, db).ListPublishedListings(t.Context())
		if !errors.Is(err, want) || err.Error() == want.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, want)
		}
		if len(db.scans) != 2 {
			t.Fatalf("scan calls = %d, want 2", len(db.scans))
		}
	})
}

func TestSetOrder(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	if err := mustNewStore(t, db).SetOrder(t.Context(), WorkPK("JOB1"), "", "ORDER1", 5000); err != nil {
		t.Fatal(err)
	}
	if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "WORK#JOB1" || sk != SortKeyMeta {
		t.Fatalf("key = (%q, %q)", pk, sk)
	}
	gotUpdate := resolveExpr(t, db.update.UpdateExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
	wantUpdate := `SET orderId = "ORDER1", amount = 5000`
	if gotUpdate != wantUpdate {
		t.Fatalf("UpdateExpression = %q, want %q", gotUpdate, wantUpdate)
	}
	gotCond := resolveExpr(t, db.update.ConditionExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
	wantCond := `(attribute_exists (PK)) AND (status = "pending") AND (pinned = true) AND (attribute_not_exists (orderId))`
	if gotCond != wantCond {
		t.Fatalf("ConditionExpression = %q, want %q", gotCond, wantCond)
	}
}

func TestSetOrderRetry(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	if err := mustNewStore(t, db).SetOrder(t.Context(), WorkPK("JOB1"), "ORDER1", "ORDER2", 5000); err != nil {
		t.Fatal(err)
	}
	if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "WORK#JOB1" || sk != SortKeyMeta {
		t.Fatalf("key = (%q, %q)", pk, sk)
	}
	gotUpdate := resolveExpr(t, db.update.UpdateExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
	wantUpdate := `SET orderId = "ORDER2", amount = 5000`
	if gotUpdate != wantUpdate {
		t.Fatalf("UpdateExpression = %q, want %q", gotUpdate, wantUpdate)
	}
	gotCond := resolveExpr(t, db.update.ConditionExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
	wantCond := `(attribute_exists (PK)) AND (status = "pending") AND (pinned = true) AND (orderId = "ORDER1")`
	if gotCond != wantCond {
		t.Fatalf("ConditionExpression = %q, want %q", gotCond, wantCond)
	}
}

func TestPublish(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	p := PublishParams{ExpiresAt: 1700000000, PinnedUntil: 1700000000, TTL: 1700000000, ManageTokenHash: "hash123"}
	if err := mustNewStore(t, db).Publish(t.Context(), WorkPK("JOB1"), "ORDER1", "mock_abc", p); err != nil {
		t.Fatal(err)
	}
	gotUpdate := resolveExpr(t, db.update.UpdateExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
	wantUpdate := `SET status = "published", paymentKey = "mock_abc", expiresAt = 1700000000, pinnedUntil = 1700000000, ttl = 1700000000, manageTokenHash = "hash123"`
	if gotUpdate != wantUpdate {
		t.Fatalf("UpdateExpression = %q, want %q", gotUpdate, wantUpdate)
	}
	gotCond := resolveExpr(t, db.update.ConditionExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
	wantCond := `(status = "pending") AND (orderId = "ORDER1")`
	if gotCond != wantCond {
		t.Fatalf("ConditionExpression = %q, want %q", gotCond, wantCond)
	}
}

func TestPublishFree(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	// Pass a non-zero PinnedUntil to prove PublishFree never writes pinnedUntil.
	p := PublishParams{ExpiresAt: 1700000000, PinnedUntil: 1700000000, TTL: 1700000000, ManageTokenHash: "hash123"}
	if err := mustNewStore(t, db).PublishFree(t.Context(), WorkPK("JOB1"), p); err != nil {
		t.Fatal(err)
	}
	if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "WORK#JOB1" || sk != SortKeyMeta {
		t.Fatalf("key = (%q, %q)", pk, sk)
	}
	gotUpdate := resolveExpr(t, db.update.UpdateExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
	wantUpdate := `SET status = "published", expiresAt = 1700000000, ttl = 1700000000, manageTokenHash = "hash123"`
	if gotUpdate != wantUpdate {
		t.Fatalf("UpdateExpression = %q, want %q", gotUpdate, wantUpdate)
	}
	gotCond := resolveExpr(t, db.update.ConditionExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
	wantCond := `(attribute_exists (PK)) AND (status = "pending") AND ((attribute_not_exists (pinned)) OR (pinned = false))`
	if gotCond != wantCond {
		t.Fatalf("ConditionExpression = %q, want %q", gotCond, wantCond)
	}
}

func TestUpdatesMapConditionFailureToNotPending(t *testing.T) {
	t.Parallel()
	db := &fakeDB{updateErr: &types.ConditionalCheckFailedException{}}
	s := mustNewStore(t, db)

	if err := s.SetOrder(t.Context(), WorkPK("JOB1"), "", "ORDER1", 5000); !errors.Is(err, ErrNotPending) {
		t.Fatalf("SetOrder err = %v", err)
	}
	if err := s.SetOrder(t.Context(), WorkPK("JOB1"), "ORDER1", "ORDER2", 5000); !errors.Is(err, ErrNotPending) {
		t.Fatalf("SetOrder retry err = %v", err)
	}
	if err := s.Publish(t.Context(), WorkPK("JOB1"), "ORDER1", "k", PublishParams{}); !errors.Is(err, ErrNotPending) {
		t.Fatalf("Publish err = %v", err)
	}
	if err := s.PublishFree(t.Context(), WorkPK("JOB1"), PublishParams{}); !errors.Is(err, ErrNotPending) {
		t.Fatalf("PublishFree err = %v", err)
	}
}

func TestSetOrderPropagatesOtherErrors(t *testing.T) {
	t.Parallel()
	want := errors.New("dynamo down")
	s := mustNewStore(t, &fakeDB{updateErr: want})

	if err := s.SetOrder(t.Context(), WorkPK("JOB1"), "ORDER1", "ORDER2", 5000); !errors.Is(err, want) || errors.Is(err, ErrNotPending) || err.Error() == want.Error() {
		t.Fatalf("SetOrder err = %v, want wrapped %v", err, want)
	}
	if err := s.Publish(t.Context(), WorkPK("JOB1"), "ORDER1", "k", PublishParams{}); !errors.Is(err, want) || errors.Is(err, ErrNotPending) || err.Error() == want.Error() {
		t.Fatalf("Publish err = %v, want wrapped %v", err, want)
	}
	if err := s.PublishFree(t.Context(), WorkPK("JOB1"), PublishParams{}); !errors.Is(err, want) || errors.Is(err, ErrNotPending) || err.Error() == want.Error() {
		t.Fatalf("PublishFree err = %v, want wrapped %v", err, want)
	}
}

func TestPutReport(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	item := ReportItem{
		PK:            ReportPartitionKey,
		SK:            ReportSK("2026-01-01T00:00:00Z", "REP1"),
		EntityType:    EntityReport,
		ID:            "REP1",
		ListingKind:   EntityWork,
		ListingID:     "JOB1",
		ListingTitle:  "English Teacher",
		ReporterEmail: "alice@example.com",
		Message:       "This listing looks like a scam.",
		Status:        ReportStatusOpen,
		CreatedAt:     "2026-01-01T00:00:00Z",
	}

	if err := mustNewStore(t, db).PutReport(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	if db.put == nil {
		t.Fatal("expected PutItem call")
	}
	if pk := str(db.put.Item["PK"]); pk != ReportPartitionKey {
		t.Fatalf("PK = %q, want %q", pk, ReportPartitionKey)
	}
	if sk := str(db.put.Item["SK"]); sk != "2026-01-01T00:00:00Z#REP1" {
		t.Fatalf("SK = %q", sk)
	}
	if entity := str(db.put.Item["entityType"]); entity != string(EntityReport) {
		t.Fatalf("entityType = %q", entity)
	}
	if status := str(db.put.Item["status"]); status != string(ReportStatusOpen) {
		t.Fatalf("status = %q", status)
	}
}

func TestPutAndGetServiceContacts(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	item := ServiceItem{
		PK:          ServicePK("S1"),
		SK:          SortKeyMeta,
		EntityType:  EntityService,
		ID:          "S1",
		Company:     "Seoul Dental",
		PosterEmail: "owner@example.com",
		KakaoTalk:   "seouldental",
		WhatsApp:    "+82-10-1234-5678",
		Instagram:   "@seouldental",
		Status:      StatusPending,
	}

	s := mustNewStore(t, db)
	if err := s.PutService(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	if _, hasContact := db.put.Item["contact"]; hasContact {
		t.Fatalf("expected empty contact to be omitted, got %v", db.put.Item["contact"])
	}
	if str(db.put.Item["posterEmail"]) != "owner@example.com" ||
		str(db.put.Item["kakaoTalk"]) != "seouldental" ||
		str(db.put.Item["whatsApp"]) != "+82-10-1234-5678" ||
		str(db.put.Item["instagram"]) != "@seouldental" {
		t.Fatalf("put item contacts = %v", db.put.Item)
	}

	db.item = db.put.Item
	got, err := s.GetService(t.Context(), "S1")
	if err != nil {
		t.Fatal(err)
	}
	if got.PosterEmail != "owner@example.com" || got.Contact != "" ||
		got.KakaoTalk != "seouldental" || got.WhatsApp != "+82-10-1234-5678" || got.Instagram != "@seouldental" {
		t.Fatalf("got service = %+v", got)
	}
}

func TestListingExpiryFieldsRoundTrip(t *testing.T) {
	t.Parallel()
	t.Run("job", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		s := mustNewStore(t, db)
		if err := s.PutWork(t.Context(), WorkItem{ID: "J1", ExpiresAt: 100, PinnedUntil: 200}); err != nil {
			t.Fatal(err)
		}
		if str(db.put.Item["expiresAt"]) != "100" || str(db.put.Item["pinnedUntil"]) != "200" {
			t.Fatalf("put job attrs = %v", db.put.Item)
		}
		db.item = db.put.Item
		got, err := s.GetWork(t.Context(), "J1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ExpiresAt != 100 || got.PinnedUntil != 200 {
			t.Fatalf("got job = %+v", got)
		}

		if err := s.PutWork(t.Context(), WorkItem{ID: "J2"}); err != nil {
			t.Fatal(err)
		}
		if _, ok := db.put.Item["expiresAt"]; ok {
			t.Fatalf("expected zero expiresAt to be omitted: %v", db.put.Item)
		}
		if _, ok := db.put.Item["pinnedUntil"]; ok {
			t.Fatalf("expected zero pinnedUntil to be omitted: %v", db.put.Item)
		}
	})

	t.Run("market", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		s := mustNewStore(t, db)
		if err := s.PutForSale(t.Context(), ForSaleItem{ID: "M1", ExpiresAt: 300, PinnedUntil: 400}); err != nil {
			t.Fatal(err)
		}
		db.item = db.put.Item
		got, err := s.GetForSale(t.Context(), "M1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ExpiresAt != 300 || got.PinnedUntil != 400 {
			t.Fatalf("got market = %+v", got)
		}
	})

	t.Run("service", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		s := mustNewStore(t, db)
		if err := s.PutService(t.Context(), ServiceItem{ID: "S1", ExpiresAt: 500, PinnedUntil: 600}); err != nil {
			t.Fatal(err)
		}
		db.item = db.put.Item
		got, err := s.GetService(t.Context(), "S1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ExpiresAt != 500 || got.PinnedUntil != 600 {
			t.Fatalf("got service = %+v", got)
		}
	})
}

func TestRemove(t *testing.T) {
	t.Parallel()
	t.Run("removes published listing when token hash matches", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		err := mustNewStore(t, db).Remove(t.Context(), WorkPK("JOB1"), "hash123", "2026-12-04T00:00:00Z", 1700000000)
		if err != nil {
			t.Fatal(err)
		}
		if db.update == nil {
			t.Fatal("expected UpdateItem call")
		}
		if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "WORK#JOB1" || sk != SortKeyMeta {
			t.Fatalf("key = (%q, %q)", pk, sk)
		}
		gotUpdate := resolveExpr(t, db.update.UpdateExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
		wantUpdate := `SET status = "removed", removedAt = "2026-12-04T00:00:00Z", ttl = 1700000000`
		if gotUpdate != wantUpdate {
			t.Fatalf("UpdateExpression = %q, want %q", gotUpdate, wantUpdate)
		}
		gotCond := resolveExpr(t, db.update.ConditionExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
		wantCond := `(attribute_exists (PK)) AND (status = "published") AND (manageTokenHash = "hash123")`
		if gotCond != wantCond {
			t.Fatalf("ConditionExpression = %q, want %q", gotCond, wantCond)
		}
	})

	t.Run("empty manageTokenHash rejected before calling db", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		err := mustNewStore(t, db).Remove(t.Context(), WorkPK("JOB1"), "", "2026-12-04T00:00:00Z", 1700000000)
		if !errors.Is(err, ErrNotPublished) {
			t.Fatalf("err = %v, want ErrNotPublished", err)
		}
		if db.update != nil {
			t.Fatal("expected UpdateItem not to be called")
		}
	})

	t.Run("condition failure maps to ErrNotPublished", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{updateErr: &types.ConditionalCheckFailedException{}}
		err := mustNewStore(t, db).Remove(t.Context(), WorkPK("JOB1"), "hash123", "2026-12-04T00:00:00Z", 1700000000)
		if !errors.Is(err, ErrNotPublished) {
			t.Fatalf("err = %v, want ErrNotPublished", err)
		}
	})

	t.Run("other dynamo errors propagate", func(t *testing.T) {
		t.Parallel()
		want := errors.New("dynamo down")
		db := &fakeDB{updateErr: want}
		err := mustNewStore(t, db).Remove(t.Context(), WorkPK("JOB1"), "hash123", "2026-12-04T00:00:00Z", 1700000000)
		if !errors.Is(err, want) || errors.Is(err, ErrNotPublished) || err.Error() == want.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, want)
		}
	})
}

func TestManageFieldsRoundTrip(t *testing.T) {
	t.Parallel()
	t.Run("job", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		s := mustNewStore(t, db)
		if err := s.PutWork(t.Context(), WorkItem{ID: "J1", ManageTokenHash: "h1", RemovedAt: "2026-12-04T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		if str(db.put.Item["manageTokenHash"]) != "h1" || str(db.put.Item["removedAt"]) != "2026-12-04T00:00:00Z" {
			t.Fatalf("put job attrs = %v", db.put.Item)
		}
		db.item = db.put.Item
		got, err := s.GetWork(t.Context(), "J1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ManageTokenHash != "h1" || got.RemovedAt != "2026-12-04T00:00:00Z" {
			t.Fatalf("got job = %+v", got)
		}

		if err := s.PutWork(t.Context(), WorkItem{ID: "J2"}); err != nil {
			t.Fatal(err)
		}
		if _, ok := db.put.Item["manageTokenHash"]; ok {
			t.Fatalf("expected empty manageTokenHash to be omitted: %v", db.put.Item)
		}
		if _, ok := db.put.Item["removedAt"]; ok {
			t.Fatalf("expected empty removedAt to be omitted: %v", db.put.Item)
		}
	})

	t.Run("market", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		s := mustNewStore(t, db)
		if err := s.PutForSale(t.Context(), ForSaleItem{ID: "M1", ManageTokenHash: "h2", RemovedAt: "2026-12-04T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		db.item = db.put.Item
		got, err := s.GetForSale(t.Context(), "M1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ManageTokenHash != "h2" || got.RemovedAt != "2026-12-04T00:00:00Z" {
			t.Fatalf("got market = %+v", got)
		}
	})

	t.Run("service", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		s := mustNewStore(t, db)
		if err := s.PutService(t.Context(), ServiceItem{ID: "S1", ManageTokenHash: "h3", RemovedAt: "2026-12-04T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		db.item = db.put.Item
		got, err := s.GetService(t.Context(), "S1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ManageTokenHash != "h3" || got.RemovedAt != "2026-12-04T00:00:00Z" {
			t.Fatalf("got service = %+v", got)
		}
	})
}

func TestPutRelay(t *testing.T) {
	t.Parallel()
	t.Run("writes normalized relay item with uniqueness guard", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		item := RelayItem{
			PK:           RelayPK("tok123"),
			SK:           SortKeyMeta,
			EntityType:   EntityRelay,
			Token:        "tok123",
			ListingKind:  EntityForSale,
			ListingID:    "M1",
			ListingTitle: "Used Bike",
			ListingURL:   "https://pyeonhee.com/market/M1",
			SenderEmail:  "alice@example.com",
			PosterEmail:  " Bob@Example.com ",
			CreatedAt:    "2026-12-07T00:00:00Z",
			TTL:          1800000000,
		}

		if err := mustNewStore(t, db).PutRelay(t.Context(), item); err != nil {
			t.Fatal(err)
		}
		if db.put == nil {
			t.Fatal("expected PutItem call")
		}
		if db.put.ConditionExpression == nil || *db.put.ConditionExpression != "attribute_not_exists(PK)" {
			t.Fatalf("ConditionExpression = %v, want attribute_not_exists(PK)", db.put.ConditionExpression)
		}
		if str(db.put.Item["PK"]) != "RELAY#tok123" ||
			str(db.put.Item["SK"]) != SortKeyMeta ||
			str(db.put.Item["entityType"]) != string(EntityRelay) ||
			str(db.put.Item["posterEmail"]) != "bob@example.com" ||
			str(db.put.Item["senderEmail"]) != "alice@example.com" ||
			str(db.put.Item["listingUrl"]) != "https://pyeonhee.com/market/M1" ||
			str(db.put.Item["ttl"]) != "1800000000" {
			t.Fatalf("put item = %v", db.put.Item)
		}
		if _, hasRepliedAt := db.put.Item["repliedAt"]; hasRepliedAt {
			t.Fatalf("expected empty repliedAt to be omitted: %v", db.put.Item)
		}
	})

	t.Run("propagates dynamo error wrapped", func(t *testing.T) {
		t.Parallel()
		want := errors.New("dynamo down")
		err := mustNewStore(t, &fakeDB{putErr: want}).PutRelay(t.Context(), RelayItem{PK: RelayPK("tok123"), SK: SortKeyMeta})
		if !errors.Is(err, want) || err.Error() == want.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, want)
		}
	})
}

func TestClaimRelay(t *testing.T) {
	t.Parallel()
	sampleOut, err := attributevalue.MarshalMap(RelayItem{
		PK:           RelayPK("tok123"),
		SK:           SortKeyMeta,
		EntityType:   EntityRelay,
		Token:        "tok123",
		ListingKind:  EntityForSale,
		ListingID:    "M1",
		ListingTitle: "Used Bike",
		ListingURL:   "https://pyeonhee.com/market/M1",
		SenderEmail:  "alice@example.com",
		PosterEmail:  "bob@example.com",
		CreatedAt:    "2026-12-07T00:00:00Z",
		RepliedAt:    "2026-12-07T01:00:00Z",
		TTL:          1800000000,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("claims valid relay with posterEmail verification", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{updateOut: sampleOut}
		got, err := mustNewStore(t, db).ClaimRelay(t.Context(), "tok123", " Bob@Example.com ", "2026-12-07T01:00:00Z", 1700000000)
		if err != nil {
			t.Fatal(err)
		}
		if db.update == nil {
			t.Fatal("expected UpdateItem call")
		}
		if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "RELAY#tok123" || sk != SortKeyMeta {
			t.Fatalf("key = (%q, %q)", pk, sk)
		}
		if db.update.ReturnValues != types.ReturnValueAllNew {
			t.Fatalf("ReturnValues = %v, want ALL_NEW", db.update.ReturnValues)
		}
		gotUpdate := resolveExpr(t, db.update.UpdateExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
		wantUpdate := `SET repliedAt = "2026-12-07T01:00:00Z"`
		if gotUpdate != wantUpdate {
			t.Fatalf("UpdateExpression = %q, want %q", gotUpdate, wantUpdate)
		}
		gotCond := resolveExpr(t, db.update.ConditionExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
		wantCond := `((attribute_exists (PK)) AND (attribute_not_exists (repliedAt)) AND (ttl > 1700000000)) AND (posterEmail = "bob@example.com")`
		if gotCond != wantCond {
			t.Fatalf("ConditionExpression = %q, want %q", gotCond, wantCond)
		}
		if got.SenderEmail != "alice@example.com" || got.PosterEmail != "bob@example.com" || got.RepliedAt != "2026-12-07T01:00:00Z" {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("omits posterEmail clause when posterEmail is empty", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{updateOut: sampleOut}
		if _, err := mustNewStore(t, db).ClaimRelay(t.Context(), "tok123", "", "2026-12-07T01:00:00Z", 1700000000); err != nil {
			t.Fatal(err)
		}
		gotCond := resolveExpr(t, db.update.ConditionExpression, db.update.ExpressionAttributeNames, db.update.ExpressionAttributeValues)
		wantCond := `(attribute_exists (PK)) AND (attribute_not_exists (repliedAt)) AND (ttl > 1700000000)`
		if gotCond != wantCond {
			t.Fatalf("ConditionExpression = %q, want %q", gotCond, wantCond)
		}
	})

	t.Run("empty token rejected before calling db", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		if _, err := mustNewStore(t, db).ClaimRelay(t.Context(), "   ", "bob@example.com", "2026-12-07T01:00:00Z", 1700000000); !errors.Is(err, ErrRelayUnavailable) {
			t.Fatalf("err = %v, want ErrRelayUnavailable", err)
		}
		if db.update != nil {
			t.Fatal("expected UpdateItem not to be called")
		}
	})

	t.Run("condition failure maps to ErrRelayUnavailable", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{updateErr: &types.ConditionalCheckFailedException{}}
		if _, err := mustNewStore(t, db).ClaimRelay(t.Context(), "tok123", "bob@example.com", "2026-12-07T01:00:00Z", 1700000000); !errors.Is(err, ErrRelayUnavailable) {
			t.Fatalf("err = %v, want ErrRelayUnavailable", err)
		}
	})

	t.Run("other dynamo errors propagate wrapped", func(t *testing.T) {
		t.Parallel()
		want := errors.New("dynamo down")
		db := &fakeDB{updateErr: want}
		_, err := mustNewStore(t, db).ClaimRelay(t.Context(), "tok123", "bob@example.com", "2026-12-07T01:00:00Z", 1700000000)
		if !errors.Is(err, want) || errors.Is(err, ErrRelayUnavailable) || err.Error() == want.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, want)
		}
	})
}
