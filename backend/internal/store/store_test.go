package store

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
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

func boolAttr(av types.AttributeValue) (bool, bool) {
	v, ok := av.(*types.AttributeValueMemberBOOL)
	if !ok {
		return false, false
	}
	return v.Value, true
}

func mustNewStore(t *testing.T, db DynamoDB) *Store {
	t.Helper()
	st, err := New(Config{DB: db, Table: "t"})
	if err != nil {
		t.Fatalf("New() unexpected error: %v", err)
	}
	return st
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

func TestGetJob(t *testing.T) {
	t.Parallel()
	av, err := attributevalue.MarshalMap(JobItem{ID: "JOB1", Status: StatusPending})
	if err != nil {
		t.Fatal(err)
	}
	db := &fakeDB{item: av}

	job, err := mustNewStore(t, db).GetJob(t.Context(), "JOB1")
	if err != nil {
		t.Fatal(err)
	}
	if job.ID != "JOB1" || job.Status != StatusPending {
		t.Fatalf("job = %+v", job)
	}
	if pk := str(db.get.Key["PK"]); pk != "JOB#JOB1" {
		t.Fatalf("PK = %q", pk)
	}
	if sk := str(db.get.Key["SK"]); sk != SortKeyMeta {
		t.Fatalf("SK = %q", sk)
	}
}

func TestGetJobNotFound(t *testing.T) {
	t.Parallel()
	_, err := mustNewStore(t, &fakeDB{}).GetJob(t.Context(), "JOB1")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestListPublishedListings(t *testing.T) {
	t.Parallel()
	jobAV, err := attributevalue.MarshalMap(JobItem{
		PK:         JobPK("J1"),
		SK:         SortKeyMeta,
		EntityType: EntityJob,
		ID:         "J1",
		Title:      "Engineer",
		Status:     StatusPublished,
	})
	if err != nil {
		t.Fatal(err)
	}
	marketAV, err := attributevalue.MarshalMap(MarketItem{
		PK:         MarketPK("M1"),
		SK:         SortKeyMeta,
		EntityType: EntityMarket,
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

	values := db.scan.ExpressionAttributeValues
	if str(values[":meta"]) != SortKeyMeta || str(values[":published"]) != string(StatusPublished) {
		t.Fatalf("scan values = %v", values)
	}
	if _, hasEntity := values[":entity"]; hasEntity {
		t.Fatalf("unexpected :entity filter in scan values: %v", values)
	}
	if len(got.Jobs) != 1 || got.Jobs[0].ID != "J1" {
		t.Fatalf("jobs = %+v", got.Jobs)
	}
	if len(got.Market) != 1 || got.Market[0].ID != "M1" {
		t.Fatalf("market = %+v", got.Market)
	}
	if len(got.Services) != 1 || got.Services[0].ID != "S1" {
		t.Fatalf("services = %+v", got.Services)
	}
}

func TestSetOrder(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	if err := mustNewStore(t, db).SetOrder(t.Context(), JobPK("JOB1"), "", "ORDER1", 5000); err != nil {
		t.Fatal(err)
	}
	if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "JOB#JOB1" || sk != SortKeyMeta {
		t.Fatalf("key = (%q, %q)", pk, sk)
	}
	wantUpdate := "SET orderId = :orderId, amount = :amount"
	if db.update.UpdateExpression == nil || *db.update.UpdateExpression != wantUpdate {
		t.Fatalf("UpdateExpression = %v, want %q", db.update.UpdateExpression, wantUpdate)
	}
	wantCond := "attribute_exists(PK) AND #status = :pending AND pinned = :pinned AND attribute_not_exists(orderId)"
	if db.update.ConditionExpression == nil || *db.update.ConditionExpression != wantCond {
		t.Fatalf("ConditionExpression = %v, want %q", db.update.ConditionExpression, wantCond)
	}
	if db.update.ExpressionAttributeNames["#status"] != "status" {
		t.Fatalf("expression attribute names = %v", db.update.ExpressionAttributeNames)
	}
	values := db.update.ExpressionAttributeValues
	if str(values[":orderId"]) != "ORDER1" || str(values[":amount"]) != "5000" || str(values[":pending"]) != string(StatusPending) {
		t.Fatalf("update values = %v", values)
	}
	if pinned, ok := boolAttr(values[":pinned"]); !ok || !pinned {
		t.Fatalf(":pinned = %v, want true", values[":pinned"])
	}
	if _, hasPrev := values[":prevOrderId"]; hasPrev {
		t.Fatalf("unexpected :prevOrderId in first checkout values: %v", values)
	}
}

func TestSetOrderRetry(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	if err := mustNewStore(t, db).SetOrder(t.Context(), JobPK("JOB1"), "ORDER1", "ORDER2", 5000); err != nil {
		t.Fatal(err)
	}
	if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "JOB#JOB1" || sk != SortKeyMeta {
		t.Fatalf("key = (%q, %q)", pk, sk)
	}
	wantUpdate := "SET orderId = :orderId, amount = :amount"
	if db.update.UpdateExpression == nil || *db.update.UpdateExpression != wantUpdate {
		t.Fatalf("UpdateExpression = %v, want %q", db.update.UpdateExpression, wantUpdate)
	}
	wantCond := "attribute_exists(PK) AND #status = :pending AND pinned = :pinned AND orderId = :prevOrderId"
	if db.update.ConditionExpression == nil || *db.update.ConditionExpression != wantCond {
		t.Fatalf("ConditionExpression = %v, want %q", db.update.ConditionExpression, wantCond)
	}
	if db.update.ExpressionAttributeNames["#status"] != "status" {
		t.Fatalf("expression attribute names = %v", db.update.ExpressionAttributeNames)
	}
	values := db.update.ExpressionAttributeValues
	if str(values[":prevOrderId"]) != "ORDER1" || str(values[":orderId"]) != "ORDER2" || str(values[":amount"]) != "5000" || str(values[":pending"]) != string(StatusPending) {
		t.Fatalf("update values = %v", values)
	}
	if pinned, ok := boolAttr(values[":pinned"]); !ok || !pinned {
		t.Fatalf(":pinned = %v, want true", values[":pinned"])
	}
}

func TestPublish(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	p := PublishParams{ExpiresAt: 1700000000, PinnedUntil: 1700000000, TTL: 1700000000, ManageTokenHash: "hash123"}
	if err := mustNewStore(t, db).Publish(t.Context(), JobPK("JOB1"), "ORDER1", "mock_abc", p); err != nil {
		t.Fatal(err)
	}
	wantUpdate := "SET #status = :published, paymentKey = :paymentKey, expiresAt = :expiresAt, pinnedUntil = :pinnedUntil, #ttl = :ttl, manageTokenHash = :manageTokenHash"
	if db.update.UpdateExpression == nil || *db.update.UpdateExpression != wantUpdate {
		t.Fatalf("UpdateExpression = %v, want %q", db.update.UpdateExpression, wantUpdate)
	}
	if db.update.ExpressionAttributeNames["#status"] != "status" || db.update.ExpressionAttributeNames["#ttl"] != "ttl" {
		t.Fatalf("expression attribute names = %v", db.update.ExpressionAttributeNames)
	}
	values := db.update.ExpressionAttributeValues
	if str(values[":paymentKey"]) != "mock_abc" ||
		str(values[":orderId"]) != "ORDER1" ||
		str(values[":expiresAt"]) != "1700000000" ||
		str(values[":pinnedUntil"]) != "1700000000" ||
		str(values[":ttl"]) != "1700000000" ||
		str(values[":manageTokenHash"]) != "hash123" {
		t.Fatalf("update values = %v", values)
	}
}

func TestPublishFree(t *testing.T) {
	t.Parallel()
	db := &fakeDB{}
	// Pass a non-zero PinnedUntil to prove PublishFree never writes pinnedUntil.
	p := PublishParams{ExpiresAt: 1700000000, PinnedUntil: 1700000000, TTL: 1700000000, ManageTokenHash: "hash123"}
	if err := mustNewStore(t, db).PublishFree(t.Context(), JobPK("JOB1"), p); err != nil {
		t.Fatal(err)
	}
	if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "JOB#JOB1" || sk != SortKeyMeta {
		t.Fatalf("key = (%q, %q)", pk, sk)
	}
	wantUpdate := "SET #status = :published, expiresAt = :expiresAt, #ttl = :ttl, manageTokenHash = :manageTokenHash"
	if db.update.UpdateExpression == nil || *db.update.UpdateExpression != wantUpdate {
		t.Fatalf("UpdateExpression = %v, want %q", db.update.UpdateExpression, wantUpdate)
	}
	wantCond := "attribute_exists(PK) AND #status = :pending AND (attribute_not_exists(pinned) OR pinned = :false)"
	if db.update.ConditionExpression == nil || *db.update.ConditionExpression != wantCond {
		t.Fatalf("ConditionExpression = %v, want %q", db.update.ConditionExpression, wantCond)
	}
	if db.update.ExpressionAttributeNames["#status"] != "status" || db.update.ExpressionAttributeNames["#ttl"] != "ttl" {
		t.Fatalf("expression attribute names = %v", db.update.ExpressionAttributeNames)
	}
	values := db.update.ExpressionAttributeValues
	if str(values[":published"]) != string(StatusPublished) ||
		str(values[":pending"]) != string(StatusPending) ||
		str(values[":expiresAt"]) != "1700000000" ||
		str(values[":ttl"]) != "1700000000" ||
		str(values[":manageTokenHash"]) != "hash123" {
		t.Fatalf("update values = %v", values)
	}
	if falseVal, ok := boolAttr(values[":false"]); !ok || falseVal {
		t.Fatalf(":false = %v, want false", values[":false"])
	}
	if _, hasPinnedUntil := values[":pinnedUntil"]; hasPinnedUntil {
		t.Fatalf("unexpected :pinnedUntil in PublishFree values: %v", values)
	}
}

func TestUpdatesMapConditionFailureToNotPending(t *testing.T) {
	t.Parallel()
	db := &fakeDB{updateErr: &types.ConditionalCheckFailedException{}}
	s := mustNewStore(t, db)

	if err := s.SetOrder(t.Context(), JobPK("JOB1"), "", "ORDER1", 5000); !errors.Is(err, ErrNotPending) {
		t.Fatalf("SetOrder err = %v", err)
	}
	if err := s.SetOrder(t.Context(), JobPK("JOB1"), "ORDER1", "ORDER2", 5000); !errors.Is(err, ErrNotPending) {
		t.Fatalf("SetOrder retry err = %v", err)
	}
	if err := s.Publish(t.Context(), JobPK("JOB1"), "ORDER1", "k", PublishParams{}); !errors.Is(err, ErrNotPending) {
		t.Fatalf("Publish err = %v", err)
	}
	if err := s.PublishFree(t.Context(), JobPK("JOB1"), PublishParams{}); !errors.Is(err, ErrNotPending) {
		t.Fatalf("PublishFree err = %v", err)
	}
}

func TestSetOrderPropagatesOtherErrors(t *testing.T) {
	t.Parallel()
	want := errors.New("dynamo down")
	s := mustNewStore(t, &fakeDB{updateErr: want})

	if err := s.SetOrder(t.Context(), JobPK("JOB1"), "ORDER1", "ORDER2", 5000); !errors.Is(err, want) || errors.Is(err, ErrNotPending) || err.Error() == want.Error() {
		t.Fatalf("SetOrder err = %v, want wrapped %v", err, want)
	}
	if err := s.Publish(t.Context(), JobPK("JOB1"), "ORDER1", "k", PublishParams{}); !errors.Is(err, want) || errors.Is(err, ErrNotPending) || err.Error() == want.Error() {
		t.Fatalf("Publish err = %v, want wrapped %v", err, want)
	}
	if err := s.PublishFree(t.Context(), JobPK("JOB1"), PublishParams{}); !errors.Is(err, want) || errors.Is(err, ErrNotPending) || err.Error() == want.Error() {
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
		ListingKind:   EntityJob,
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
		if err := s.PutJob(t.Context(), JobItem{ID: "J1", ExpiresAt: 100, PinnedUntil: 200}); err != nil {
			t.Fatal(err)
		}
		if str(db.put.Item["expiresAt"]) != "100" || str(db.put.Item["pinnedUntil"]) != "200" {
			t.Fatalf("put job attrs = %v", db.put.Item)
		}
		db.item = db.put.Item
		got, err := s.GetJob(t.Context(), "J1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ExpiresAt != 100 || got.PinnedUntil != 200 {
			t.Fatalf("got job = %+v", got)
		}

		if err := s.PutJob(t.Context(), JobItem{ID: "J2"}); err != nil {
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
		if err := s.PutMarket(t.Context(), MarketItem{ID: "M1", ExpiresAt: 300, PinnedUntil: 400}); err != nil {
			t.Fatal(err)
		}
		db.item = db.put.Item
		got, err := s.GetMarket(t.Context(), "M1")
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
		err := mustNewStore(t, db).Remove(t.Context(), JobPK("JOB1"), "hash123", "2026-12-04T00:00:00Z", 1700000000)
		if err != nil {
			t.Fatal(err)
		}
		if db.update == nil {
			t.Fatal("expected UpdateItem call")
		}
		if pk, sk := str(db.update.Key["PK"]), str(db.update.Key["SK"]); pk != "JOB#JOB1" || sk != SortKeyMeta {
			t.Fatalf("key = (%q, %q)", pk, sk)
		}
		wantUpdate := "SET #status = :removed, removedAt = :removedAt, #ttl = :ttl"
		if db.update.UpdateExpression == nil || *db.update.UpdateExpression != wantUpdate {
			t.Fatalf("UpdateExpression = %v, want %q", db.update.UpdateExpression, wantUpdate)
		}
		wantCond := "attribute_exists(PK) AND #status = :published AND manageTokenHash = :manageTokenHash"
		if db.update.ConditionExpression == nil || *db.update.ConditionExpression != wantCond {
			t.Fatalf("ConditionExpression = %v, want %q", db.update.ConditionExpression, wantCond)
		}
		if db.update.ExpressionAttributeNames["#status"] != "status" || db.update.ExpressionAttributeNames["#ttl"] != "ttl" {
			t.Fatalf("expression attribute names = %v", db.update.ExpressionAttributeNames)
		}
		values := db.update.ExpressionAttributeValues
		if str(values[":removed"]) != string(StatusRemoved) ||
			str(values[":published"]) != string(StatusPublished) ||
			str(values[":manageTokenHash"]) != "hash123" ||
			str(values[":removedAt"]) != "2026-12-04T00:00:00Z" ||
			str(values[":ttl"]) != "1700000000" {
			t.Fatalf("update values = %v", values)
		}
	})

	t.Run("empty manageTokenHash rejected before calling db", func(t *testing.T) {
		t.Parallel()
		db := &fakeDB{}
		err := mustNewStore(t, db).Remove(t.Context(), JobPK("JOB1"), "", "2026-12-04T00:00:00Z", 1700000000)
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
		err := mustNewStore(t, db).Remove(t.Context(), JobPK("JOB1"), "hash123", "2026-12-04T00:00:00Z", 1700000000)
		if !errors.Is(err, ErrNotPublished) {
			t.Fatalf("err = %v, want ErrNotPublished", err)
		}
	})

	t.Run("other dynamo errors propagate", func(t *testing.T) {
		t.Parallel()
		want := errors.New("dynamo down")
		db := &fakeDB{updateErr: want}
		err := mustNewStore(t, db).Remove(t.Context(), JobPK("JOB1"), "hash123", "2026-12-04T00:00:00Z", 1700000000)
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
		if err := s.PutJob(t.Context(), JobItem{ID: "J1", ManageTokenHash: "h1", RemovedAt: "2026-12-04T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		if str(db.put.Item["manageTokenHash"]) != "h1" || str(db.put.Item["removedAt"]) != "2026-12-04T00:00:00Z" {
			t.Fatalf("put job attrs = %v", db.put.Item)
		}
		db.item = db.put.Item
		got, err := s.GetJob(t.Context(), "J1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ManageTokenHash != "h1" || got.RemovedAt != "2026-12-04T00:00:00Z" {
			t.Fatalf("got job = %+v", got)
		}

		if err := s.PutJob(t.Context(), JobItem{ID: "J2"}); err != nil {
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
		if err := s.PutMarket(t.Context(), MarketItem{ID: "M1", ManageTokenHash: "h2", RemovedAt: "2026-12-04T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		db.item = db.put.Item
		got, err := s.GetMarket(t.Context(), "M1")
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
			ListingKind:  EntityMarket,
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
		ListingKind:  EntityMarket,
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
		wantUpdate := "SET repliedAt = :repliedAt"
		if db.update.UpdateExpression == nil || *db.update.UpdateExpression != wantUpdate {
			t.Fatalf("UpdateExpression = %v, want %q", db.update.UpdateExpression, wantUpdate)
		}
		wantCond := "attribute_exists(PK) AND attribute_not_exists(repliedAt) AND #ttl > :now AND posterEmail = :posterEmail"
		if db.update.ConditionExpression == nil || *db.update.ConditionExpression != wantCond {
			t.Fatalf("ConditionExpression = %v, want %q", db.update.ConditionExpression, wantCond)
		}
		if db.update.ExpressionAttributeNames["#ttl"] != "ttl" {
			t.Fatalf("ExpressionAttributeNames = %v", db.update.ExpressionAttributeNames)
		}
		vals := db.update.ExpressionAttributeValues
		if str(vals[":repliedAt"]) != "2026-12-07T01:00:00Z" ||
			str(vals[":now"]) != "1700000000" ||
			str(vals[":posterEmail"]) != "bob@example.com" {
			t.Fatalf("ExpressionAttributeValues = %v", vals)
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
		wantCond := "attribute_exists(PK) AND attribute_not_exists(repliedAt) AND #ttl > :now"
		if db.update.ConditionExpression == nil || *db.update.ConditionExpression != wantCond {
			t.Fatalf("ConditionExpression = %v, want %q", db.update.ConditionExpression, wantCond)
		}
		if _, hasPoster := db.update.ExpressionAttributeValues[":posterEmail"]; hasPoster {
			t.Fatalf("unexpected :posterEmail value: %v", db.update.ExpressionAttributeValues)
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
