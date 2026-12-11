package store

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

type ForSaleItem struct {
	PK              string      `dynamodbav:"PK"`
	SK              string      `dynamodbav:"SK"`
	EntityType      EntityType  `dynamodbav:"entityType"`
	ID              string      `dynamodbav:"id"`
	Title           string      `dynamodbav:"title"`
	Location        string      `dynamodbav:"location"`
	Price           string      `dynamodbav:"price"`
	Description     string      `dynamodbav:"description"`
	Images          []string    `dynamodbav:"images"`
	Tags            []string    `dynamodbav:"tags"`
	PosterEmail     string      `dynamodbav:"posterEmail"`
	EmailOption     EmailOption `dynamodbav:"emailOption"`
	Pinned          bool        `dynamodbav:"pinned"`
	Status          Status      `dynamodbav:"status"`
	CreatedAt       string      `dynamodbav:"createdAt"`
	OrderID         string      `dynamodbav:"orderId,omitempty"`
	Amount          int64       `dynamodbav:"amount,omitempty"`
	PaymentKey      string      `dynamodbav:"paymentKey,omitempty"`
	ExpiresAt       int64       `dynamodbav:"expiresAt,omitempty"`
	PinnedUntil     int64       `dynamodbav:"pinnedUntil,omitempty"`
	TTL             int64       `dynamodbav:"ttl,omitempty"`
	ManageTokenHash string      `dynamodbav:"manageTokenHash,omitempty"`
	RemovedAt       string      `dynamodbav:"removedAt,omitempty"`
}

func (s *Store) GetForSale(ctx context.Context, id string) (ForSaleItem, error) {
	var item ForSaleItem
	err := s.getMeta(ctx, ForSalePK(id), &item)
	return item, err
}

func (s *Store) PutForSale(ctx context.Context, item ForSaleItem) error {
	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return fmt.Errorf("marshal for-sale: %w", err)
	}
	if _, err := s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           &s.table,
		Item:                av,
		ConditionExpression: new("attribute_not_exists(PK)"),
	}); err != nil {
		return fmt.Errorf("put for-sale: %w", err)
	}
	return nil
}
