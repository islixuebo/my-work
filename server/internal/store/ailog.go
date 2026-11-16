package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// AILog 是一次模型调用的记录（token 用量与估算费用）。
type AILog struct {
	ID               string    `bson:"_id,omitempty" json:"id"`
	Time             time.Time `bson:"time" json:"time"`
	Feature          string    `bson:"feature" json:"feature"`
	Model            string    `bson:"model" json:"model"`
	PromptTokens     int       `bson:"promptTokens" json:"promptTokens"`
	CompletionTokens int       `bson:"completionTokens" json:"completionTokens"`
	CachedTokens     int       `bson:"cachedTokens" json:"cachedTokens"`
	TotalTokens      int       `bson:"totalTokens" json:"totalTokens"`
	Cost             float64   `bson:"cost" json:"cost"`
}

func (s *Store) SaveAILog(ctx context.Context, l AILog) error {
	if l.ID == "" {
		l.ID = primitive.NewObjectID().Hex()
	}
	_, err := s.aiLogs.InsertOne(ctx, l)
	return err
}

func (s *Store) ListAILogs(ctx context.Context, limit int64) ([]AILog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	cur, err := s.aiLogs.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{"time", -1}}).SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	logs := make([]AILog, 0)
	if err := cur.All(ctx, &logs); err != nil {
		return nil, err
	}
	return logs, nil
}

// AIPricingPrice 是单个模型的单价（元/百万 token）。
type AIPricingPrice struct {
	Input       float64 `bson:"input" json:"input"`
	CachedInput float64 `bson:"cachedInput" json:"cachedInput"`
	Output      float64 `bson:"output" json:"output"`
}

// AIPricing 是可维护的模型单价表，存于 app_config:_id=ai_pricing。
type AIPricing struct {
	Prices    map[string]AIPricingPrice `bson:"prices" json:"prices"`
	UpdatedAt time.Time                 `bson:"updatedAt" json:"updatedAt"`
}

func (s *Store) GetAIPricing(ctx context.Context) (*AIPricing, error) {
	var p AIPricing
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "ai_pricing"}).Decode(&p)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &p, err
}

func (s *Store) SaveAIPricing(ctx context.Context, p *AIPricing) error {
	p.UpdatedAt = time.Now()
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "ai_pricing"},
		bson.M{"$set": p}, options.Update().SetUpsert(true))
	return err
}
