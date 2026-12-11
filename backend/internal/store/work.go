package store

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

type WorkItem struct {
	PK              string      `dynamodbav:"PK"`
	SK              string      `dynamodbav:"SK"`
	EntityType      EntityType  `dynamodbav:"entityType"`
	ID              string      `dynamodbav:"id"`
	Title           string      `dynamodbav:"title"`
	Location        string      `dynamodbav:"location"`
	EmploymentType  string      `dynamodbav:"employmentType"`
	Track           string      `dynamodbav:"track"`
	Tags            []string    `dynamodbav:"tags"`
	Area            string      `dynamodbav:"area"`
	Korean          string      `dynamodbav:"korean,omitempty"`
	Description     string      `dynamodbav:"description"`
	Logo            string      `dynamodbav:"logo,omitempty"`
	Pinned          bool        `dynamodbav:"pinned"`
	Status          Status      `dynamodbav:"status"`
	CreatedAt       string      `dynamodbav:"createdAt"`
	PosterEmail     string      `dynamodbav:"posterEmail"`
	EmailOption     EmailOption `dynamodbav:"emailOption"`
	OrderID         string      `dynamodbav:"orderId,omitempty"`
	Amount          int64       `dynamodbav:"amount,omitempty"`
	PaymentKey      string      `dynamodbav:"paymentKey,omitempty"`
	ExpiresAt       int64       `dynamodbav:"expiresAt,omitempty"`
	PinnedUntil     int64       `dynamodbav:"pinnedUntil,omitempty"`
	TTL             int64       `dynamodbav:"ttl,omitempty"`
	ManageTokenHash string      `dynamodbav:"manageTokenHash,omitempty"`
	RemovedAt       string      `dynamodbav:"removedAt,omitempty"`
}

func (s *Store) GetWork(ctx context.Context, id string) (WorkItem, error) {
	var item WorkItem
	err := s.getMeta(ctx, WorkPK(id), &item)
	return item, err
}

func (s *Store) PutWork(ctx context.Context, item WorkItem) error {
	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return fmt.Errorf("marshal work: %w", err)
	}
	if _, err := s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           &s.table,
		Item:                av,
		ConditionExpression: new("attribute_not_exists(PK)"),
	}); err != nil {
		return fmt.Errorf("put work: %w", err)
	}
	return nil
}
