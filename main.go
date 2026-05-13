package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"floci-api/internal/handler"
	"floci-api/internal/publisher"
	"floci-api/internal/repository"
	"floci-api/internal/usecases"
	"floci-api/internal/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	region := getenv("AWS_REGION", "us-east-1")
	endpoint := os.Getenv("AWS_ENDPOINT_URL")
	tableName := getenv("TABLE_NAME", "transactions")
	topicName := getenv("TOPIC_NAME", "transactions")
	queueName := getenv("QUEUE_NAME", "transactions")

	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		log.Fatalf("load aws config: %v", err)
	}

	ddb := dynamodb.NewFromConfig(cfg, applyEndpointDDB(endpoint))
	snsc := sns.NewFromConfig(cfg, applyEndpointSNS(endpoint))
	sqsc := sqs.NewFromConfig(cfg, applyEndpointSQS(endpoint))

	if err := ensureTable(ctx, ddb, tableName); err != nil {
		log.Fatalf("ensure table: %v", err)
	}

	topicArn, queueURL, err := ensureMessaging(ctx, snsc, sqsc, topicName, queueName)
	if err != nil {
		log.Fatalf("ensure messaging: %v", err)
	}
	log.Printf("topic=%s queue=%s", topicArn, queueURL)

	repo := repository.New(ddb, tableName)
	pub := publisher.New(snsc, topicArn)

	income := usecases.NewIncome(pub)
	outcome := usecases.NewOutcome(pub)
	balance := usecases.NewBalance(repo)

	w := worker.New(sqsc, queueURL, repo)
	go func() {
		if err := w.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("worker stopped: %v", err)
		}
	}()

	h := handler.New(income, outcome, balance)
	srv := &http.Server{
		Addr:    ":" + getenv("PORT", "8080"),
		Handler: h.Router(),
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

func applyEndpointDDB(endpoint string) func(*dynamodb.Options) {
	return func(o *dynamodb.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
	}
}

func applyEndpointSNS(endpoint string) func(*sns.Options) {
	return func(o *sns.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
	}
}

func applyEndpointSQS(endpoint string) func(*sqs.Options) {
	return func(o *sqs.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
	}
}

func ensureTable(ctx context.Context, db *dynamodb.Client, name string) error {
	_, err := db.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(name),
		AttributeDefinitions: []ddbtypes.AttributeDefinition{
			{AttributeName: aws.String("id"), AttributeType: ddbtypes.ScalarAttributeTypeS},
		},
		KeySchema: []ddbtypes.KeySchemaElement{
			{AttributeName: aws.String("id"), KeyType: ddbtypes.KeyTypeHash},
		},
		BillingMode: ddbtypes.BillingModePayPerRequest,
	})
	if err != nil {
		var exists *ddbtypes.ResourceInUseException
		if errors.As(err, &exists) {
			return nil
		}
		return err
	}
	return nil
}

func ensureMessaging(ctx context.Context, snsc *sns.Client, sqsc *sqs.Client, topic, queue string) (string, string, error) {
	topicOut, err := snsc.CreateTopic(ctx, &sns.CreateTopicInput{Name: aws.String(topic)})
	if err != nil {
		return "", "", err
	}

	queueOut, err := sqsc.CreateQueue(ctx, &sqs.CreateQueueInput{QueueName: aws.String(queue)})
	if err != nil {
		return "", "", err
	}

	attrs, err := sqsc.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       queueOut.QueueUrl,
		AttributeNames: []sqstypes.QueueAttributeName{sqstypes.QueueAttributeNameQueueArn},
	})
	if err != nil {
		return "", "", err
	}
	queueArn := attrs.Attributes[string(sqstypes.QueueAttributeNameQueueArn)]

	_, err = snsc.Subscribe(ctx, &sns.SubscribeInput{
		TopicArn: topicOut.TopicArn,
		Protocol: aws.String("sqs"),
		Endpoint: aws.String(queueArn),
		Attributes: map[string]string{
			"RawMessageDelivery": "true",
		},
		ReturnSubscriptionArn: true,
	})
	if err != nil {
		return "", "", err
	}

	return *topicOut.TopicArn, *queueOut.QueueUrl, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
