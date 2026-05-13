package repository

import (
	"context"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"
)

func (r *Repository) SaveOutcome(ctx context.Context, amount float64) error {
	_, err := r.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(r.table),
		Item: map[string]types.AttributeValue{
			"id":         &types.AttributeValueMemberS{Value: uuid.NewString()},
			"type":       &types.AttributeValueMemberS{Value: "outcome"},
			"amount":     &types.AttributeValueMemberN{Value: strconv.FormatFloat(amount, 'f', -1, 64)},
			"created_at": &types.AttributeValueMemberS{Value: time.Now().UTC().Format(time.RFC3339Nano)},
		},
	})
	return err
}
