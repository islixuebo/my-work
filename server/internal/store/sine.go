package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// SINEConfig 是 SINE 访问统计的凭证配置，单条记录 _id=sine。
type SINEConfig struct {
	BaseURL     string    `bson:"baseUrl"`
	LoginPath   string    `bson:"loginPath"`
	Username    string    `bson:"username"`
	PasswordEnc string    `bson:"passwordEnc"`
	Token       string    `bson:"token"`
	UpdatedAt   time.Time `bson:"updatedAt"`
}

// SINEDept 是账号 → 部门映射（_id=sine_dept_map 的 departments 字段）。
type SINEDept struct {
	Room   string `bson:"room" json:"room"`
	Center string `bson:"center" json:"center"`
	Group  string `bson:"group" json:"group"`
}

// SINESnapshot 是最近一次聚合结果缓存，单条记录 _id=sine_snapshot。
type SINESnapshot struct {
	JSON        string    `bson:"json"`
	TimeRange   string    `bson:"timeRange"`
	GeneratedAt time.Time `bson:"generatedAt"`
}

func (s *Store) GetSINEConfig(ctx context.Context) (*SINEConfig, error) {
	var c SINEConfig
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "sine"}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &c, err
}

func (s *Store) SaveSINEConfig(ctx context.Context, c *SINEConfig) error {
	c.UpdatedAt = time.Now()
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "sine"},
		bson.M{"$set": c}, options.Update().SetUpsert(true))
	return err
}

// SINEDBConfig 是 SINE DB 直连统计的只读账号配置，单条记录 _id=sine_db。
type SINEDBConfig struct {
	URL         string    `bson:"url"`
	User        string    `bson:"user"`
	PasswordEnc string    `bson:"passwordEnc"`
	UpdatedAt   time.Time `bson:"updatedAt"`
}

func (s *Store) GetSINEDBConfig(ctx context.Context) (*SINEDBConfig, error) {
	var c SINEDBConfig
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "sine_db"}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &c, err
}

func (s *Store) SaveSINEDBConfig(ctx context.Context, c *SINEDBConfig) error {
	c.UpdatedAt = time.Now()
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "sine_db"},
		bson.M{"$set": c}, options.Update().SetUpsert(true))
	return err
}

func (s *Store) GetSINEDeptMap(ctx context.Context) (map[string]SINEDept, error) {
	var doc struct {
		Departments map[string]SINEDept `bson:"departments"`
	}
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "sine_dept_map"}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return map[string]SINEDept{}, nil
	}
	if doc.Departments == nil {
		return map[string]SINEDept{}, err
	}
	return doc.Departments, err
}

func (s *Store) SaveSINEDeptMap(ctx context.Context, m map[string]SINEDept) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "sine_dept_map"},
		bson.M{"$set": bson.M{"departments": m}}, options.Update().SetUpsert(true))
	return err
}

func (s *Store) GetSINESnapshot(ctx context.Context) (*SINESnapshot, error) {
	var snap SINESnapshot
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "sine_snapshot"}).Decode(&snap)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &snap, err
}

func (s *Store) SaveSINESnapshot(ctx context.Context, snap *SINESnapshot) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "sine_snapshot"},
		bson.M{"$set": snap}, options.Update().SetUpsert(true))
	return err
}

// SINDailyRaw 是某一天的原始访问统计（_id=sine_daily_YYYY-MM-DD）。
type SINDailyRaw struct {
	Date        string    `bson:"date"`
	JSON        string    `bson:"json"`
	GeneratedAt time.Time `bson:"generatedAt"`
}

func (s *Store) SaveSINDailyRaw(ctx context.Context, date, raw string) error {
	doc := SINDailyRaw{Date: date, JSON: raw, GeneratedAt: time.Now()}
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "sine_daily_" + date},
		bson.M{"$set": doc}, options.Update().SetUpsert(true))
	return err
}

func (s *Store) ListSINDailyRaw(ctx context.Context, start, end string) ([]SINDailyRaw, error) {
	cur, err := s.jiraConfig.Find(ctx, bson.M{"_id": bson.M{
		"$gte": "sine_daily_" + start, "$lte": "sine_daily_" + end,
	}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []SINDailyRaw
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}
