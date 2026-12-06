package store

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

// JobItem is the DynamoDB representation of a job listing.
type JobItem struct {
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

// GetJob retrieves a job listing by id. Returns [ErrNotFound] if absent.
func (s *Store) GetJob(ctx context.Context, id string) (JobItem, error) {
	var item JobItem
	err := s.getMeta(ctx, JobPK(id), &item)
	return item, err
}

// PutJob inserts a new job listing, failing if its partition key already exists.
func (s *Store) PutJob(ctx context.Context, item JobItem) error {
	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return fmt.Errorf("marshal job: %w", err)
	}
	if _, err := s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           &s.table,
		Item:                av,
		ConditionExpression: new("attribute_not_exists(PK)"),
	}); err != nil {
		return fmt.Errorf("put job error: %w", err)
	}
	return nil
}
