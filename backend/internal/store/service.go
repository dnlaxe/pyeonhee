package store

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

// ServiceItem is the DynamoDB representation of a service directory listing.
type ServiceItem struct {
	PK              string     `dynamodbav:"PK"`
	SK              string     `dynamodbav:"SK"`
	EntityType      EntityType `dynamodbav:"entityType"`
	ID              string     `dynamodbav:"id"`
	Company         string     `dynamodbav:"company"`
	Location        string     `dynamodbav:"location"`
	Logo            string     `dynamodbav:"logo"`
	Blurb           string     `dynamodbav:"blurb"`
	PosterEmail     string     `dynamodbav:"posterEmail,omitempty"`
	Contact         string     `dynamodbav:"contact,omitempty"`
	Webpage         string     `dynamodbav:"webpage,omitempty"`
	KakaoTalk       string     `dynamodbav:"kakaoTalk,omitempty"`
	WhatsApp        string     `dynamodbav:"whatsApp,omitempty"`
	Instagram       string     `dynamodbav:"instagram,omitempty"`
	Tags            []string   `dynamodbav:"tags"`
	Pinned          bool       `dynamodbav:"pinned"`
	Status          Status     `dynamodbav:"status"`
	CreatedAt       string     `dynamodbav:"createdAt"`
	OrderID         string     `dynamodbav:"orderId,omitempty"`
	Amount          int64      `dynamodbav:"amount,omitempty"`
	PaymentKey      string     `dynamodbav:"paymentKey,omitempty"`
	ExpiresAt       int64      `dynamodbav:"expiresAt,omitempty"`
	PinnedUntil     int64      `dynamodbav:"pinnedUntil,omitempty"`
	TTL             int64      `dynamodbav:"ttl,omitempty"`
	ManageTokenHash string     `dynamodbav:"manageTokenHash,omitempty"`
	RemovedAt       string     `dynamodbav:"removedAt,omitempty"`
}

// PutService inserts a new service listing, failing if its partition key already exists.
func (s *Store) PutService(ctx context.Context, service ServiceItem) error {
	av, err := attributevalue.MarshalMap(service)
	if err != nil {
		return fmt.Errorf("marshal service: %w", err)
	}
	if _, err := s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           &s.table,
		Item:                av,
		ConditionExpression: new("attribute_not_exists(PK)"),
	}); err != nil {
		return fmt.Errorf("put service: %w", err)
	}
	return nil
}

// GetService retrieves a service listing by id. Returns [ErrNotFound] if absent.
func (s *Store) GetService(ctx context.Context, id string) (ServiceItem, error) {
	var item ServiceItem
	err := s.getMeta(ctx, ServicePK(id), &item)
	return item, err
}
