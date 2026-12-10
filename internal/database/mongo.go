package database

import (
	"context"
	"log"
	"net/url"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type DB struct {
	Client   *mongo.Client
	Database *mongo.Database
}

func Connect(mongoURI string) (*DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	clientOpts := options.Client().
		ApplyURI(mongoURI).
		SetMaxPoolSize(10).
		SetMinPoolSize(1).
		SetConnectTimeout(4 * time.Second).
		SetServerSelectionTimeout(4 * time.Second)

	client, err := mongo.Connect(ctx, clientOpts)
	if err != nil {
		return nil, err
	}

	if err := client.Ping(ctx, nil); err != nil {
		return nil, err
	}

	dbName := extractDBName(mongoURI)
	db := client.Database(dbName)
	log.Printf("[MongoDB] Terhubung ke database: %s", dbName)

	ensureIndexes(ctx, db)

	return &DB{
		Client:   client,
		Database: db,
	}, nil
}

func extractDBName(mongoURI string) string {
	u, err := url.Parse(mongoURI)
	if err == nil {
		name := strings.TrimPrefix(u.Path, "/")
		if name != "" {
			return name
		}
	}
	return "kas_osis"
}

func ensureIndexes(ctx context.Context, db *mongo.Database) {
	// Compound Partial Unique Index pada transactions:
	// Mencegah duplikasi pembayaran kas untuk anggota & periode yang sama jika memberId ada dan type == "in"
	txCol := db.Collection("transactions")
	txIdx := mongo.IndexModel{
		Keys: bson.D{
			{Key: "memberId", Value: 1},
			{Key: "period", Value: 1},
			{Key: "type", Value: 1},
		},
		Options: options.Index().
			SetUnique(true).
			SetPartialFilterExpression(bson.M{
				"memberId": bson.M{"$exists": true, "$ne": nil},
				"type":     "in",
			}),
	}
	if _, err := txCol.Indexes().CreateOne(ctx, txIdx); err != nil {
		log.Printf("[MongoDB Index Warning] transactions index: %v", err)
	}

	// Index pada paymentorders
	poCol := db.Collection("paymentorders")
	poIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "orderId", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "memberId", Value: 1}, {Key: "status", Value: 1}},
		},
	}
	if _, err := poCol.Indexes().CreateMany(ctx, poIndexes); err != nil {
		log.Printf("[MongoDB Index Warning] paymentorders index: %v", err)
	}
}
