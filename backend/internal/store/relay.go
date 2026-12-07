package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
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

	cond := "attribute_exists(PK) AND attribute_not_exists(repliedAt) AND #ttl > :now"
	values := map[string]types.AttributeValue{
		":repliedAt": &types.AttributeValueMemberS{Value: repliedAt},
		":now":       &types.AttributeValueMemberN{Value: strconv.FormatInt(now, 10)},
	}
	if poster := strings.ToLower(strings.TrimSpace(posterEmail)); poster != "" {
		cond += " AND posterEmail = :posterEmail"
		values[":posterEmail"] = &types.AttributeValueMemberS{Value: poster}
	}

	res, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:        &s.table,
		Key:              metaKey(RelayPK(token)),
		UpdateExpression: new("SET repliedAt = :repliedAt"),
		ExpressionAttributeNames: map[string]string{
			"#ttl": "ttl",
		},
		ConditionExpression:       &cond,
		ExpressionAttributeValues: values,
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
