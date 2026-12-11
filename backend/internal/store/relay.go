package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type RelayItem struct {
	PK           string     `dynamodbav:"PK"`
	SK           string     `dynamodbav:"SK"`
	EntityType   EntityType `dynamodbav:"entityType"`
	Token        string     `dynamodbav:"token"`
	ListingKind  EntityType `dynamodbav:"listingKind"`
	ListingID    string     `dynamodbav:"listingId"`
	ListingTitle string     `dynamodbav:"listingTitle"`
	ListingURL   string     `dynamodbav:"listingUrl"`
	SenderEmail  string     `dynamodbav:"senderEmail"`
	PosterEmail  string     `dynamodbav:"posterEmail"`
	CreatedAt    string     `dynamodbav:"createdAt"`
	RepliedAt    string     `dynamodbav:"repliedAt,omitempty"`
	TTL          int64      `dynamodbav:"ttl"`
}

func (s *Store) PutRelay(ctx context.Context, item RelayItem) error {
	item.PosterEmail = strings.ToLower(strings.TrimSpace(item.PosterEmail))
	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return fmt.Errorf("marshal relay: %w", err)
	}
	if _, err := s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           &s.table,
		Item:                av,
		ConditionExpression: new("attribute_not_exists(PK)"),
	}); err != nil {
		return fmt.Errorf("put relay: %w", err)
	}
	return nil
}

func (s *Store) ClaimRelay(ctx context.Context, token, posterEmail, repliedAt string, now int64) (RelayItem, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return RelayItem{}, ErrRelayUnavailable
	}

	update := expression.Set(expression.Name("repliedAt"), expression.Value(repliedAt))
	cond := expression.And(
		expression.AttributeExists(expression.Name("PK")),
		expression.AttributeNotExists(expression.Name("repliedAt")),
		expression.Name("ttl").GreaterThan(expression.Value(now)),
	)
	if poster := strings.ToLower(strings.TrimSpace(posterEmail)); poster != "" {
		cond = cond.And(expression.Name("posterEmail").Equal(expression.Value(poster)))
	}

	expr, err := expression.NewBuilder().
		WithUpdate(update).
		WithCondition(cond).
		Build()
	if err != nil {
		return RelayItem{}, fmt.Errorf("build claim relay expression: %w", err)
	}

	res, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 &s.table,
		Key:                       metaKey(RelayPK(token)),
		UpdateExpression:          expr.Update(),
		ConditionExpression:       expr.Condition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		ReturnValues:              types.ReturnValueAllNew,
	})
	if err != nil {
		return RelayItem{}, mapCondErr("claim relay", err, ErrRelayUnavailable)
	}

	var item RelayItem
	if err := attributevalue.UnmarshalMap(res.Attributes, &item); err != nil {
		return RelayItem{}, fmt.Errorf("unmarshal relay: %w", err)
	}
	return item, nil
}
