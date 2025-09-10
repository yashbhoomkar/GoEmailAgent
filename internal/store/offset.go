package store

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options" 
)

var ErrNotFound = errors.New("not found")

type OffsetDoc struct {
	ID        string    `bson:"_id"`
	Value     int64     `bson:"value"`
	UpdatedAt time.Time `bson:"updated_at"`
}

type OffsetRepo struct {
	db  *mongo.Database
	col *mongo.Collection
}

func NewOffsetRepo(client *mongo.Client, dbName, colName string) *OffsetRepo {
	if client == nil {
		return nil
	}
	db := client.Database(dbName)
	return &OffsetRepo{db: db, col: db.Collection(colName)}
}

// Upsert sets the offset value (create if missing).
func (r *OffsetRepo) Upsert(ctx context.Context, v int64) error {
	doc := bson.M{
		"_id":        "offset",
		"value":      v,
		"updated_at": time.Now(),
	}
	opts := options.Update().SetUpsert(true)                     
	_, err := r.col.UpdateByID(ctx, "offset", bson.M{"$set": doc}, opts)
	return err
}

func (r *OffsetRepo) Get(ctx context.Context) (OffsetDoc, error) {
	var out OffsetDoc
	err := r.col.FindOne(ctx, bson.M{"_id": "offset"}).Decode(&out)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return out, ErrNotFound
	}
	return out, err
}

func (r *OffsetRepo) Delete(ctx context.Context) error {
	res, err := r.col.DeleteOne(ctx, bson.M{"_id": "offset"})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}
