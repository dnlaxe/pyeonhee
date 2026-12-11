package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type Status string

type EntityType string

type ReportStatus string

type EmailOption string

const (
	SortKeyMeta = "META"

	StatusPending   Status = "pending"
	StatusPublished Status = "published"
	StatusRemoved   Status = "removed"

	EntityJob     EntityType = "job"
	EntityMarket  EntityType = "market"
	EntityService EntityType = "service"
	EntityReport  EntityType = "report"
	EntityRelay   EntityType = "relay"

	ReportPartitionKey              = "REPORT"
	ReportStatusOpen   ReportStatus = "open"

	EmailOptionHide EmailOption = "hide"
	EmailOptionShow EmailOption = "show"

	PendingTTL             = 24 * time.Hour
	RemovedTTL             = 30 * 24 * time.Hour
	RelayTTL               = 30 * 24 * time.Hour
	JobListingDuration     = 60 * 24 * time.Hour
	MarketListingDuration  = 14 * 24 * time.Hour
	ServiceListingDuration = 180 * 24 * time.Hour
)

type PublishParams struct {
	ExpiresAt       int64
	PinnedUntil     int64
	TTL             int64
	ManageTokenHash string
}

var (
	ErrInvalidConfig    = errors.New("invalid config")
	ErrNotFound         = errors.New("not found")
	ErrNotPending       = errors.New("listing is not awaiting payment")
	ErrNotPublished     = errors.New("listing is not published")
	ErrRelayUnavailable = errors.New("relay is expired, already used, or unauthorized")
)

type DynamoDB interface {
	GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	Scan(ctx context.Context, params *dynamodb.ScanInput, optFns ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error)
	UpdateItem(ctx context.Context, params *dynamodb.UpdateItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
}

type Config struct {
	DB    DynamoDB
	Table string
}

type Store struct {
	db    DynamoDB
	table string
}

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

func JobPK(id string) string               { return "JOB#" + id }
func MarketPK(id string) string            { return "MARKET#" + id }
func ServicePK(id string) string           { return "SERVICE#" + id }
func RelayPK(token string) string          { return "RELAY#" + token }
func ReportSK(createdAt, id string) string { return createdAt + "#" + id }

func metaKey(pk string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{
		"PK": &types.AttributeValueMemberS{Value: pk},
		"SK": &types.AttributeValueMemberS{Value: SortKeyMeta},
	}
}

type PublishedListings struct {
	Jobs     []JobItem
	Market   []MarketItem
	Services []ServiceItem
}

func (s *Store) ListPublishedListings(ctx context.Context) (PublishedListings, error) {
	expr, err := expression.NewBuilder().
		WithFilter(expression.And(
			expression.Name("SK").Equal(expression.Value(SortKeyMeta)),
			expression.Name("status").Equal(expression.Value(StatusPublished)),
		)).
		Build()
	if err != nil {
		return PublishedListings{}, fmt.Errorf("build scan listings expression: %w", err)
	}

	var out PublishedListings
	var startKey map[string]types.AttributeValue

	for {
		res, err := s.db.Scan(ctx, &dynamodb.ScanInput{
			TableName:                 &s.table,
			FilterExpression:          expr.Filter(),
			ExpressionAttributeNames:  expr.Names(),
			ExpressionAttributeValues: expr.Values(),
			ExclusiveStartKey:         startKey,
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

func (s *Store) updateMeta(
	ctx context.Context,
	pk string,
	update expression.UpdateBuilder,
	cond expression.ConditionBuilder,
	op string,
	condErr error,
) error {
	expr, err := expression.NewBuilder().
		WithUpdate(update).
		WithCondition(cond).
		Build()
	if err != nil {
		return fmt.Errorf("build %s expression: %w", op, err)
	}
	_, err = s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 &s.table,
		Key:                       metaKey(pk),
		UpdateExpression:          expr.Update(),
		ConditionExpression:       expr.Condition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
	})
	return mapCondErr(op, err, condErr)
}

func (s *Store) SetOrder(ctx context.Context, pk, prevOrderID, orderID string, amount int64) error {
	update := expression.
		Set(expression.Name("orderId"), expression.Value(orderID)).
		Set(expression.Name("amount"), expression.Value(amount))

	orderCond := expression.AttributeNotExists(expression.Name("orderId"))
	if prevOrderID != "" {
		orderCond = expression.Name("orderId").Equal(expression.Value(prevOrderID))
	}
	cond := expression.And(
		expression.AttributeExists(expression.Name("PK")),
		expression.Name("status").Equal(expression.Value(StatusPending)),
		expression.Name("pinned").Equal(expression.Value(true)),
		orderCond,
	)

	return s.updateMeta(ctx, pk, update, cond, "set order", ErrNotPending)
}

func (s *Store) Publish(ctx context.Context, pk, orderID, paymentKey string, p PublishParams) error {
	update := expression.
		Set(expression.Name("status"), expression.Value(StatusPublished)).
		Set(expression.Name("paymentKey"), expression.Value(paymentKey)).
		Set(expression.Name("expiresAt"), expression.Value(p.ExpiresAt)).
		Set(expression.Name("pinnedUntil"), expression.Value(p.PinnedUntil)).
		Set(expression.Name("ttl"), expression.Value(p.TTL)).
		Set(expression.Name("manageTokenHash"), expression.Value(p.ManageTokenHash))

	cond := expression.And(
		expression.Name("status").Equal(expression.Value(StatusPending)),
		expression.Name("orderId").Equal(expression.Value(orderID)),
	)

	return s.updateMeta(ctx, pk, update, cond, "publish", ErrNotPending)
}

func (s *Store) PublishFree(ctx context.Context, pk string, p PublishParams) error {
	update := expression.
		Set(expression.Name("status"), expression.Value(StatusPublished)).
		Set(expression.Name("expiresAt"), expression.Value(p.ExpiresAt)).
		Set(expression.Name("ttl"), expression.Value(p.TTL)).
		Set(expression.Name("manageTokenHash"), expression.Value(p.ManageTokenHash))

	cond := expression.And(
		expression.AttributeExists(expression.Name("PK")),
		expression.Name("status").Equal(expression.Value(StatusPending)),
		expression.Or(
			expression.AttributeNotExists(expression.Name("pinned")),
			expression.Name("pinned").Equal(expression.Value(false)),
		),
	)

	return s.updateMeta(ctx, pk, update, cond, "publish free", ErrNotPending)
}

func (s *Store) Remove(ctx context.Context, pk, manageTokenHash, removedAt string, ttl int64) error {
	if manageTokenHash == "" {
		return ErrNotPublished
	}
	update := expression.
		Set(expression.Name("status"), expression.Value(StatusRemoved)).
		Set(expression.Name("removedAt"), expression.Value(removedAt)).
		Set(expression.Name("ttl"), expression.Value(ttl))

	cond := expression.And(
		expression.AttributeExists(expression.Name("PK")),
		expression.Name("status").Equal(expression.Value(StatusPublished)),
		expression.Name("manageTokenHash").Equal(expression.Value(manageTokenHash)),
	)

	return s.updateMeta(ctx, pk, update, cond, "remove", ErrNotPublished)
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
