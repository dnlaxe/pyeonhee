/*
Package store provides single-table AWS DynamoDB persistence for jobs, market
listings, services, and user reports.

Construct a concrete [*Store] with [New] and a [Config]. State transitions
([Store.SetOrder], [Store.Publish], [Store.PublishFree], [Store.Remove]) use
DynamoDB conditional writes and map condition failures to [ErrNotPending] or
[ErrNotPublished].
*/
package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Status represents the publication lifecycle state of a listing.
type Status string

// EntityType identifies the stored record kind in the single-table schema.
type EntityType string

// ReportStatus represents the moderation state of a user report.
type ReportStatus string

// EmailOption controls whether a poster's email is shown publicly or hidden
// behind the relay contact form.
type EmailOption string

// DynamoDB keys, domain enum values, and listing TTL/expiry durations.
const (
	SortKeyMeta = "META"

	StatusPending   Status = "pending"
	StatusPublished Status = "published"
	StatusRemoved   Status = "removed"

	EntityJob     EntityType = "job"
	EntityMarket  EntityType = "market"
	EntityService EntityType = "service"
	EntityReport  EntityType = "report"

	ReportPartitionKey              = "REPORT"
	ReportStatusOpen   ReportStatus = "open"

	EmailOptionHide EmailOption = "hide"
	EmailOptionShow EmailOption = "show"

	PendingTTL             = 24 * time.Hour
	RemovedTTL             = 30 * 24 * time.Hour
	JobListingDuration     = 60 * 24 * time.Hour
	MarketListingDuration  = 14 * 24 * time.Hour
	ServiceListingDuration = 180 * 24 * time.Hour
)

// PublishParams holds expiration, TTL, and manage-token metadata written when
// transitioning a listing to [StatusPublished].
type PublishParams struct {
	ExpiresAt       int64
	PinnedUntil     int64
	TTL             int64
	ManageTokenHash string
}

// Sentinel errors returned by [New] and [Store] operations.
var (
	ErrInvalidConfig = errors.New("invalid config")
	ErrNotFound      = errors.New("not found")
	ErrNotPending    = errors.New("listing is not awaiting payment")
	ErrNotPublished  = errors.New("listing is not published")
)

// DynamoDB is the minimal AWS DynamoDB client subset required by [Store].
type DynamoDB interface {
	GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	Scan(ctx context.Context, params *dynamodb.ScanInput, optFns ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error)
	UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
}

// Config configures [New]. Both DB and Table are required.
type Config struct {
	// Required: DynamoDB client implementation.
	DB DynamoDB

	// Required: DynamoDB table name.
	Table string
}

// Store persists and queries listings and reports in DynamoDB.
type Store struct {
	db    DynamoDB
	table string
}

// New validates cfg and returns a concrete [*Store]. Returns [ErrInvalidConfig]
// when cfg.DB is nil or cfg.Table is blank.
func New(cfg Config) (*Store, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("%w: db client is required", ErrInvalidConfig)
	}
	table := strings.TrimSpace(cfg.Table)
	if table == "" {
		return nil, fmt.Errorf("%w: table name is required", ErrInvalidConfig)
	}
	return &Store{db: cfg.DB, table: table}, nil
}

// JobPK returns the DynamoDB partition key for a job listing.
func JobPK(id string) string { return "JOB#" + id }

// MarketPK returns the DynamoDB partition key for a market listing.
func MarketPK(id string) string { return "MARKET#" + id }

// ServicePK returns the DynamoDB partition key for a service listing.
func ServicePK(id string) string { return "SERVICE#" + id }

// ReportSK returns the DynamoDB sort key for a report item.
func ReportSK(createdAt, id string) string { return createdAt + "#" + id }

func metaKey(pk string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{
		"PK": &types.AttributeValueMemberS{Value: pk},
		"SK": &types.AttributeValueMemberS{Value: SortKeyMeta},
	}
}

// PublishedListings groups all published job, market, and service items
// returned by [Store.ListPublishedListings].
type PublishedListings struct {
	Jobs     []JobItem
	Market   []MarketItem
	Services []ServiceItem
}

// ListPublishedListings scans all META items with status [StatusPublished]
// across paginated DynamoDB responses and groups them by [EntityType].
func (s *Store) ListPublishedListings(ctx context.Context) (PublishedListings, error) {
	var out PublishedListings
	var startKey map[string]types.AttributeValue

	for {
		res, err := s.db.Scan(ctx, &dynamodb.ScanInput{
			TableName:        &s.table,
			FilterExpression: new("SK = :meta AND #status = :published"),
			ExpressionAttributeNames: map[string]string{
				"#status": "status",
			},
			ExpressionAttributeValues: map[string]types.AttributeValue{
				":meta":      &types.AttributeValueMemberS{Value: SortKeyMeta},
				":published": &types.AttributeValueMemberS{Value: string(StatusPublished)},
			},
			ExclusiveStartKey: startKey,
		})
		if err != nil {
			return PublishedListings{}, fmt.Errorf("scan listings: %w", err)
		}

		for _, raw := range res.Items {
			entity, ok := raw["entityType"].(*types.AttributeValueMemberS)
			if !ok {
				continue
			}
			switch EntityType(entity.Value) {
			case EntityJob:
				var item JobItem
				if err := attributevalue.UnmarshalMap(raw, &item); err != nil {
					return PublishedListings{}, fmt.Errorf("unmarshal job: %w", err)
				}
				out.Jobs = append(out.Jobs, item)
			case EntityMarket:
				var item MarketItem
				if err := attributevalue.UnmarshalMap(raw, &item); err != nil {
					return PublishedListings{}, fmt.Errorf("unmarshal market: %w", err)
				}
				out.Market = append(out.Market, item)
			case EntityService:
				var item ServiceItem
				if err := attributevalue.UnmarshalMap(raw, &item); err != nil {
					return PublishedListings{}, fmt.Errorf("unmarshal service: %w", err)
				}
				out.Services = append(out.Services, item)
			}
		}

		if len(res.LastEvaluatedKey) == 0 {
			break
		}
		startKey = res.LastEvaluatedKey
	}

	return out, nil
}

func (s *Store) getMeta(ctx context.Context, pk string, out any) error {
	res, err := s.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: &s.table,
		Key:       metaKey(pk),
	})
	if err != nil {
		return fmt.Errorf("get %s: %w", pk, err)
	}
	if res.Item == nil {
		return ErrNotFound
	}
	if err := attributevalue.UnmarshalMap(res.Item, out); err != nil {
		return fmt.Errorf("unmarshal %s: %w", pk, err)
	}
	return nil
}

// SetOrder atomically assigns orderID and amount on a pending pinned listing.
// Pass a non-empty prevOrderID to replace an existing pending order on retry.
// Returns [ErrNotPending] if the conditional check fails.
func (s *Store) SetOrder(ctx context.Context, pk, prevOrderID, orderID string, amount int64) error {
	cond := "attribute_exists(PK) AND #status = :pending AND pinned = :pinned AND attribute_not_exists(orderId)"
	values := map[string]types.AttributeValue{
		":orderId": &types.AttributeValueMemberS{Value: orderID},
		":amount":  &types.AttributeValueMemberN{Value: strconv.FormatInt(amount, 10)},
		":pending": &types.AttributeValueMemberS{Value: string(StatusPending)},
		":pinned":  &types.AttributeValueMemberBOOL{Value: true},
	}
	if prevOrderID != "" {
		cond = "attribute_exists(PK) AND #status = :pending AND pinned = :pinned AND orderId = :prevOrderId"
		values[":prevOrderId"] = &types.AttributeValueMemberS{Value: prevOrderID}
	}
	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           &s.table,
		Key:                 metaKey(pk),
		UpdateExpression:    new("SET orderId = :orderId, amount = :amount"),
		ConditionExpression: &cond,
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: values,
	})
	return mapCondErr("set order", err, ErrNotPending)
}

// Publish transitions a pending paid listing matching orderID to
// [StatusPublished] and records paymentKey and p. Returns [ErrNotPending] on
// conditional check failure.
func (s *Store) Publish(ctx context.Context, pk, orderID, paymentKey string, p PublishParams) error {
	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:        &s.table,
		Key:              metaKey(pk),
		UpdateExpression: new("SET #status = :published, paymentKey = :paymentKey, expiresAt = :expiresAt, pinnedUntil = :pinnedUntil, #ttl = :ttl, manageTokenHash = :manageTokenHash"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
			"#ttl":    "ttl",
		},
		ConditionExpression: new("#status = :pending AND orderId = :orderId"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":published":       &types.AttributeValueMemberS{Value: string(StatusPublished)},
			":pending":         &types.AttributeValueMemberS{Value: string(StatusPending)},
			":orderId":         &types.AttributeValueMemberS{Value: orderID},
			":paymentKey":      &types.AttributeValueMemberS{Value: paymentKey},
			":expiresAt":       &types.AttributeValueMemberN{Value: strconv.FormatInt(p.ExpiresAt, 10)},
			":pinnedUntil":     &types.AttributeValueMemberN{Value: strconv.FormatInt(p.PinnedUntil, 10)},
			":ttl":             &types.AttributeValueMemberN{Value: strconv.FormatInt(p.TTL, 10)},
			":manageTokenHash": &types.AttributeValueMemberS{Value: p.ManageTokenHash},
		},
	})
	return mapCondErr("publish", err, ErrNotPending)
}

// PublishFree transitions an unpinned pending listing to [StatusPublished]
// without setting pinnedUntil. Returns [ErrNotPending] on conditional check
// failure.
func (s *Store) PublishFree(ctx context.Context, pk string, p PublishParams) error {
	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:        &s.table,
		Key:              metaKey(pk),
		UpdateExpression: new("SET #status = :published, expiresAt = :expiresAt, #ttl = :ttl, manageTokenHash = :manageTokenHash"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
			"#ttl":    "ttl",
		},
		ConditionExpression: new("attribute_exists(PK) AND #status = :pending AND (attribute_not_exists(pinned) OR pinned = :false)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":published":       &types.AttributeValueMemberS{Value: string(StatusPublished)},
			":pending":         &types.AttributeValueMemberS{Value: string(StatusPending)},
			":false":           &types.AttributeValueMemberBOOL{Value: false},
			":expiresAt":       &types.AttributeValueMemberN{Value: strconv.FormatInt(p.ExpiresAt, 10)},
			":ttl":             &types.AttributeValueMemberN{Value: strconv.FormatInt(p.TTL, 10)},
			":manageTokenHash": &types.AttributeValueMemberS{Value: p.ManageTokenHash},
		},
	})
	return mapCondErr("publish free", err, ErrNotPending)
}

// Remove transitions a published listing matching manageTokenHash to
// [StatusRemoved] with removedAt and ttl. Returns [ErrNotPublished] when
// manageTokenHash is empty or the conditional check fails.
func (s *Store) Remove(ctx context.Context, pk, manageTokenHash, removedAt string, ttl int64) error {
	if manageTokenHash == "" {
		return ErrNotPublished
	}
	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:        &s.table,
		Key:              metaKey(pk),
		UpdateExpression: new("SET #status = :removed, removedAt = :removedAt, #ttl = :ttl"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
			"#ttl":    "ttl",
		},
		ConditionExpression: new("attribute_exists(PK) AND #status = :published AND manageTokenHash = :manageTokenHash"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":removed":         &types.AttributeValueMemberS{Value: string(StatusRemoved)},
			":published":       &types.AttributeValueMemberS{Value: string(StatusPublished)},
			":manageTokenHash": &types.AttributeValueMemberS{Value: manageTokenHash},
			":removedAt":       &types.AttributeValueMemberS{Value: removedAt},
			":ttl":             &types.AttributeValueMemberN{Value: strconv.FormatInt(ttl, 10)},
		},
	})
	return mapCondErr("remove", err, ErrNotPublished)
}

func mapCondErr(op string, err, target error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*types.ConditionalCheckFailedException](err); ok {
		return target
	}
	return fmt.Errorf("%s: %w", op, err)
}
