package repository

import "github.com/aws/aws-sdk-go-v2/service/dynamodb"

type Repository struct {
	db    *dynamodb.Client
	table string
}

func New(db *dynamodb.Client, table string) *Repository {
	return &Repository{db: db, table: table}
}
