package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// AIOutput 是一次 AI 生成结果的留存（周报/纪要/摘要/风险分析）。
type AIOutput struct {
	ID        string    `bson:"_id" json:"id"`
	Feature   string    `bson:"feature" json:"feature"`
	Title     string    `bson:"title" json:"title"`
	Content   string    `bson:"content" json:"content"`
	Model     string    `bson:"model" json:"model"`
	RefType   string    `bson:"refType" json:"refType"` // sprint / meeting / epic
	RefID     string    `bson:"refId" json:"refId"`
	CreatedAt time.Time `bson:"createdAt" json:"createdAt"`
}

func (s *Store) CreateAIOutput(ctx context.Context, o *AIOutput) error {
	o.ID = primitive.NewObjectID().Hex()
	o.CreatedAt = time.Now()
	_, err := s.aiOutputs.InsertOne(ctx, o)
	return err
}

func (s *Store) ListAIOutputs(ctx context.Context, feature, refType, refID string, limit int64) ([]AIOutput, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	f := bson.M{}
	if feature != "" {
		f["feature"] = feature
	}
	if refType != "" {
		f["refType"] = refType
	}
	if refID != "" {
		f["refId"] = refID
	}
	cur, err := s.aiOutputs.Find(ctx, f, options.Find().SetSort(bson.D{{"createdAt", -1}}).SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []AIOutput{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) DeleteAIOutput(ctx context.Context, id string) error {
	_, err := s.aiOutputs.DeleteOne(ctx, bson.M{"_id": id})
	return err
}
