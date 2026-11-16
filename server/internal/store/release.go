package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Release 是一次版本发布记录（版本号 + 需求清单）。
type Release struct {
	ID         string    `bson:"_id,omitempty" json:"id"`
	Project    string    `bson:"project" json:"project"`
	Version    string    `bson:"version" json:"version"`
	IssueKeys  []string  `bson:"issueKeys" json:"issueKeys"`
	Count      int       `bson:"count" json:"count"`
	ReleasedAt time.Time `bson:"releasedAt" json:"releasedAt"`
}

func (s *Store) SaveRelease(ctx context.Context, r Release) error {
	if r.ID == "" {
		r.ID = primitive.NewObjectID().Hex()
	}
	_, err := s.releases.InsertOne(ctx, r)
	return err
}

func (s *Store) ListReleases(ctx context.Context, project string, limit int64) ([]Release, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	filter := bson.M{}
	if project != "" {
		filter["project"] = project
	}
	cur, err := s.releases.Find(ctx, filter, options.Find().SetSort(bson.D{{"releasedAt", -1}}).SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]Release, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}
