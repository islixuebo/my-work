package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// User 是工作台用户。Source=local 为本地用户（带密码），domain 为域账号（预留，密码由域认证）。
type User struct {
	ID          string    `bson:"_id" json:"id"`
	Username    string    `bson:"username" json:"username"`
	DisplayName string    `bson:"displayName" json:"displayName"`
	Source      string    `bson:"source" json:"source"` // local | domain
	Domain      string    `bson:"domain" json:"domain"` // 域账号预留（如 TCL）
	Email       string    `bson:"email" json:"email"`
	Dept        string    `bson:"dept" json:"dept"`
	Role        string    `bson:"role" json:"role"`     // admin | user
	Enabled     bool      `bson:"enabled" json:"enabled"`
	Note        string    `bson:"note" json:"note"`
	PasswordEnc string    `bson:"passwordEnc" json:"-"`
	PasswordSet bool      `bson:"-" json:"passwordSet"`
	CreatedAt   time.Time `bson:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time `bson:"updatedAt" json:"updatedAt"`
}

func (s *Store) initUserIndexes(ctx context.Context) {
	_, _ = s.users.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"username", 1}}, Options: options.Index().SetUnique(true),
	})
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	cur, err := s.users.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{"username", 1}}))
	if err != nil {
		return nil, err
	}
	out := []User{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].PasswordSet = out[i].PasswordEnc != ""
	}
	return out, nil
}

func (s *Store) GetUser(ctx context.Context, id string) (*User, error) {
	var u User
	err := s.users.FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.PasswordSet = u.PasswordEnc != ""
	return &u, nil
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	var u User
	err := s.users.FindOne(ctx, bson.M{"username": username}).Decode(&u)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.PasswordSet = u.PasswordEnc != ""
	return &u, nil
}

func (s *Store) CreateUser(ctx context.Context, u *User) error {
	u.ID = primitive.NewObjectID().Hex()
	u.CreatedAt, u.UpdatedAt = time.Now(), time.Now()
	_, err := s.users.InsertOne(ctx, u)
	return err
}

func (s *Store) UpdateUser(ctx context.Context, u *User) error {
	old, err := s.GetUser(ctx, u.ID)
	if err != nil || old == nil {
		if err == nil {
			err = mongo.ErrNoDocuments
		}
		return err
	}
	if u.PasswordEnc == "" {
		u.PasswordEnc = old.PasswordEnc // 未改密码时保留原密文
	}
	u.CreatedAt, u.UpdatedAt = old.CreatedAt, time.Now()
	_, err = s.users.ReplaceOne(ctx, bson.M{"_id": u.ID}, u)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, id string) error {
	_, err := s.users.DeleteOne(ctx, bson.M{"_id": id})
	return err
}
