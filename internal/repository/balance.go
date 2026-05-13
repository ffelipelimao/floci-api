package repository

import (
	"context"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func (r *Repository) GetBalance(ctx context.Context) (float64, error) {
	var balance float64
	var startKey map[string]types.AttributeValue

	for {
		out, err := r.db.Scan(ctx, &dynamodb.ScanInput{
			TableName:            aws.String(r.table),
			ProjectionExpression: aws.String("#t, amount"),
			ExpressionAttributeNames: map[string]string{
				"#t": "type",
			},
			ExclusiveStartKey: startKey,
		})
		if err != nil {
			return 0, err
		}

		for _, item := range out.Items {
			amtAttr, ok := item["amount"].(*types.AttributeValueMemberN)
			if !ok {
				continue
			}
			amt, err := strconv.ParseFloat(amtAttr.Value, 64)
			if err != nil {
				continue
			}
			typAttr, _ := item["type"].(*types.AttributeValueMemberS)
			if typAttr != nil && typAttr.Value == "outcome" {
				balance -= amt
			} else {
				balance += amt
			}
		}

		if len(out.LastEvaluatedKey) == 0 {
			break
		}
		startKey = out.LastEvaluatedKey
	}

	return balance, nil
}
