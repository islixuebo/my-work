package store

import (
	"context"
	_ "embed"
	"encoding/json"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

//go:embed seed/ai_accounts.json
var aiSeedJSON []byte

// AIAccount 是一个 AI 编程工具账号，密码以密文形式存放。
type AIAccount struct {
	ID             string    `bson:"_id" json:"id"`
	Account        string    `bson:"account" json:"account"`
	Tool           string    `bson:"tool" json:"tool"`
	Owner          string    `bson:"owner" json:"owner"`
	QuotaExhausted bool      `bson:"quotaExhausted" json:"quotaExhausted"`
	PasswordEnc    string    `bson:"passwordEnc" json:"-"`
	PasswordSet    bool      `bson:"-" json:"passwordSet"`
	Note           string    `bson:"note" json:"note"`
	CreatedAt      time.Time `bson:"createdAt" json:"createdAt"`
	UpdatedAt      time.Time `bson:"updatedAt" json:"updatedAt"`
}

type AIPerson struct {
	ID        string    `bson:"_id" json:"id"`
	Name      string    `bson:"name" json:"name"`
	Dept      string    `bson:"dept" json:"dept"`
	CreatedAt time.Time `bson:"createdAt" json:"createdAt"`
}

type AILink struct {
	ID      string `bson:"_id" json:"id"`
	Person  string `bson:"person" json:"person"`
	Account string `bson:"account" json:"account"`
}

// AIUsage.scope 为 account 或 person；month 为 2026-09 这类月份或 estimate（预计每月）。
type AIUsage struct {
	ID    string  `bson:"_id" json:"id"`
	Scope string  `bson:"scope" json:"scope"`
	Key   string  `bson:"key" json:"key"`
	Month string  `bson:"month" json:"month"`
	Value float64 `bson:"value" json:"value"`
}

type AIAdmin struct {
	Salt string `bson:"salt"`
	Hash string `bson:"hash"`
}

func (s *Store) initAIIndexes(ctx context.Context) {
	_, _ = s.aiAccounts.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"account", 1}}, Options: options.Index().SetUnique(true),
	})
	_, _ = s.aiPeople.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"name", 1}}, Options: options.Index().SetUnique(true),
	})
	_, _ = s.aiLinks.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"person", 1}, {"account", 1}}, Options: options.Index().SetUnique(true),
	})
	_, _ = s.aiUsages.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"scope", 1}, {"key", 1}, {"month", 1}}, Options: options.Index().SetUnique(true),
	})
}

// SeedAIAccounts 首次启动时导入 HTML 统计表中的账号、人员、使用关系和用量（幂等）。
func (s *Store) SeedAIAccounts(ctx context.Context) error {
	n, err := s.aiAccounts.CountDocuments(ctx, bson.M{})
	if err != nil || n > 0 {
		return err
	}
	var seed struct {
		Accounts []AIAccount `json:"accounts"`
		People   []AIPerson  `json:"people"`
		Links    []AILink    `json:"links"`
		Usages   []AIUsage   `json:"usages"`
	}
	if err := json.Unmarshal(aiSeedJSON, &seed); err != nil {
		return err
	}
	now := time.Now()
	accDocs := make([]any, 0, len(seed.Accounts))
	for _, a := range seed.Accounts {
		a.ID, a.CreatedAt, a.UpdatedAt = primitive.NewObjectID().Hex(), now, now
		accDocs = append(accDocs, a)
	}
	peopleDocs := make([]any, 0, len(seed.People))
	for _, p := range seed.People {
		p.ID, p.CreatedAt = primitive.NewObjectID().Hex(), now
		peopleDocs = append(peopleDocs, p)
	}
	linkDocs := make([]any, 0, len(seed.Links))
	for _, l := range seed.Links {
		l.ID = primitive.NewObjectID().Hex()
		linkDocs = append(linkDocs, l)
	}
	usageDocs := make([]any, 0, len(seed.Usages))
	for _, u := range seed.Usages {
		u.ID = primitive.NewObjectID().Hex()
		usageDocs = append(usageDocs, u)
	}
	if _, err := s.aiAccounts.InsertMany(ctx, accDocs); err != nil {
		return err
	}
	if _, err := s.aiPeople.InsertMany(ctx, peopleDocs); err != nil {
		return err
	}
	if _, err := s.aiLinks.InsertMany(ctx, linkDocs); err != nil {
		return err
	}
	if _, err := s.aiUsages.InsertMany(ctx, usageDocs); err != nil {
		return err
	}
	return nil
}

func (s *Store) ListAIAccounts(ctx context.Context) ([]AIAccount, error) {
	cur, err := s.aiAccounts.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{"account", 1}}))
	if err != nil {
		return nil, err
	}
	out := []AIAccount{}
	err = cur.All(ctx, &out)
	return out, err
}

func (s *Store) GetAIAccount(ctx context.Context, id string) (*AIAccount, error) {
	var a AIAccount
	err := s.aiAccounts.FindOne(ctx, bson.M{"_id": id}).Decode(&a)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &a, err
}

func (s *Store) GetAIAccountByName(ctx context.Context, name string) (*AIAccount, error) {
	var a AIAccount
	err := s.aiAccounts.FindOne(ctx, bson.M{"account": name}).Decode(&a)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &a, err
}

func (s *Store) CreateAIAccount(ctx context.Context, a *AIAccount) error {
	a.ID = primitive.NewObjectID().Hex()
	a.CreatedAt, a.UpdatedAt = time.Now(), time.Now()
	_, err := s.aiAccounts.InsertOne(ctx, a)
	return err
}

func (s *Store) UpdateAIAccount(ctx context.Context, a *AIAccount) error {
	old, err := s.GetAIAccount(ctx, a.ID)
	if err != nil || old == nil {
		if err == nil {
			err = mongo.ErrNoDocuments
		}
		return err
	}
	a.CreatedAt, a.UpdatedAt = old.CreatedAt, time.Now()
	_, err = s.aiAccounts.ReplaceOne(ctx, bson.M{"_id": a.ID}, a)
	return err
}

func (s *Store) DeleteAIAccount(ctx context.Context, id string) error {
	a, err := s.GetAIAccount(ctx, id)
	if err != nil || a == nil {
		if err == nil {
			err = mongo.ErrNoDocuments
		}
		return err
	}
	if _, err := s.aiAccounts.DeleteOne(ctx, bson.M{"_id": id}); err != nil {
		return err
	}
	if _, err := s.aiLinks.DeleteMany(ctx, bson.M{"account": a.Account}); err != nil {
		return err
	}
	_, err = s.aiUsages.DeleteMany(ctx, bson.M{"scope": "account", "key": a.Account})
	return err
}

func (s *Store) ListAIPeople(ctx context.Context) ([]AIPerson, error) {
	cur, err := s.aiPeople.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{"dept", 1}, {"name", 1}}))
	if err != nil {
		return nil, err
	}
	out := []AIPerson{}
	err = cur.All(ctx, &out)
	return out, err
}

func (s *Store) GetAIPerson(ctx context.Context, id string) (*AIPerson, error) {
	var p AIPerson
	err := s.aiPeople.FindOne(ctx, bson.M{"_id": id}).Decode(&p)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &p, err
}

func (s *Store) CreateAIPerson(ctx context.Context, p *AIPerson) error {
	p.ID, p.CreatedAt = primitive.NewObjectID().Hex(), time.Now()
	_, err := s.aiPeople.InsertOne(ctx, p)
	return err
}

func (s *Store) UpdateAIPerson(ctx context.Context, p *AIPerson) error {
	old, err := s.GetAIPerson(ctx, p.ID)
	if err != nil || old == nil {
		if err == nil {
			err = mongo.ErrNoDocuments
		}
		return err
	}
	p.CreatedAt = old.CreatedAt
	_, err = s.aiPeople.ReplaceOne(ctx, bson.M{"_id": p.ID}, p)
	return err
}

func (s *Store) DeleteAIPerson(ctx context.Context, id string) error {
	p, err := s.GetAIPerson(ctx, id)
	if err != nil || p == nil {
		if err == nil {
			err = mongo.ErrNoDocuments
		}
		return err
	}
	if _, err := s.aiPeople.DeleteOne(ctx, bson.M{"_id": id}); err != nil {
		return err
	}
	if _, err := s.aiLinks.DeleteMany(ctx, bson.M{"person": p.Name}); err != nil {
		return err
	}
	_, err = s.aiUsages.DeleteMany(ctx, bson.M{"scope": "person", "key": p.Name})
	return err
}

func (s *Store) ListAILinks(ctx context.Context) ([]AILink, error) {
	cur, err := s.aiLinks.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{"person", 1}, {"account", 1}}))
	if err != nil {
		return nil, err
	}
	out := []AILink{}
	err = cur.All(ctx, &out)
	return out, err
}

func (s *Store) CreateAILink(ctx context.Context, l *AILink) (*AILink, error) {
	l.ID = primitive.NewObjectID().Hex()
	_, err := s.aiLinks.UpdateOne(ctx,
		bson.M{"person": l.Person, "account": l.Account},
		bson.M{"$setOnInsert": l}, options.Update().SetUpsert(true))
	if err != nil {
		return nil, err
	}
	var out AILink
	err = s.aiLinks.FindOne(ctx, bson.M{"person": l.Person, "account": l.Account}).Decode(&out)
	return &out, err
}

func (s *Store) DeleteAILink(ctx context.Context, id string) error {
	_, err := s.aiLinks.DeleteOne(ctx, bson.M{"_id": id})
	return err
}

func (s *Store) ListAIUsages(ctx context.Context) ([]AIUsage, error) {
	cur, err := s.aiUsages.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{"scope", 1}, {"key", 1}, {"month", 1}}))
	if err != nil {
		return nil, err
	}
	out := []AIUsage{}
	err = cur.All(ctx, &out)
	return out, err
}

func (s *Store) UpsertAIUsage(ctx context.Context, u *AIUsage) (*AIUsage, error) {
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	var out AIUsage
	err := s.aiUsages.FindOneAndUpdate(ctx,
		bson.M{"scope": u.Scope, "key": u.Key, "month": u.Month},
		bson.M{"$set": bson.M{"value": u.Value}, "$setOnInsert": bson.M{"_id": primitive.NewObjectID().Hex()}},
		opts).Decode(&out)
	return &out, err
}

func (s *Store) DeleteAIUsage(ctx context.Context, id string) error {
	_, err := s.aiUsages.DeleteOne(ctx, bson.M{"_id": id})
	return err
}

func (s *Store) GetAIAdmin(ctx context.Context) (*AIAdmin, error) {
	var a AIAdmin
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "ai_admin"}).Decode(&a)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &a, err
}

func (s *Store) SaveAIAdmin(ctx context.Context, a *AIAdmin) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "ai_admin"},
		bson.M{"$set": a}, options.Update().SetUpsert(true))
	return err
}
