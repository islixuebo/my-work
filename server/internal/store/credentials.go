package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// CredAttachment 是凭证下挂的一个附件文件元数据。
type CredAttachment struct {
	ID         string `bson:"id" json:"id"`
	Name       string `bson:"name" json:"name"`    // 原始文件名
	StoredName string `bson:"storedName" json:"-"` // 磁盘存储名（不对外）
	Size       int64  `bson:"size" json:"size"`
	UploadedAt string `bson:"uploadedAt" json:"uploadedAt"`
}

// Credential 是一条账号密码记录，密码与加密区文本均以密文存放。
type Credential struct {
	ID          string           `bson:"_id" json:"id"`
	Username    string           `bson:"username" json:"username"`
	PasswordEnc string           `bson:"passwordEnc" json:"-"`
	PasswordSet bool             `bson:"-" json:"passwordSet"`
	SecretEnc   string           `bson:"secretEnc" json:"-"`
	SecretSet   bool             `bson:"-" json:"secretSet"`
	Category    string           `bson:"category" json:"category"`       // 归属：个人 / 公司（选项可配置）
	AccountType string           `bson:"accountType" json:"accountType"` // 账号类型：邮箱/数据库/系统/其他（选项可配置）
	Account     string           `bson:"account" json:"account"`         // 账号值
	Note        string           `bson:"note" json:"note"`
	Attachments []CredAttachment `bson:"attachments" json:"attachments"`
	CreatedAt   time.Time        `bson:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time        `bson:"updatedAt" json:"updatedAt"`
}

// CredOptions 是账号密码管理页各字段的可选值字典（单条记录 _id=cred_options）。
type CredOptions struct {
	Categories   []string `bson:"categories" json:"categories"`
	AccountTypes []string `bson:"accountTypes" json:"accountTypes"`
}

func (s *Store) ListCredentials(ctx context.Context) ([]Credential, error) {
	cur, err := s.credentials.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{"updatedAt", -1}}))
	if err != nil {
		return nil, err
	}
	out := []Credential{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].PasswordSet = out[i].PasswordEnc != ""
		out[i].SecretSet = out[i].SecretEnc != ""
		if out[i].Attachments == nil {
			out[i].Attachments = []CredAttachment{}
		}
	}
	return out, nil
}

func (s *Store) GetCredential(ctx context.Context, id string) (*Credential, error) {
	var c Credential
	err := s.credentials.FindOne(ctx, bson.M{"_id": id}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.PasswordSet = c.PasswordEnc != ""
	c.SecretSet = c.SecretEnc != ""
	if c.Attachments == nil {
		c.Attachments = []CredAttachment{}
	}
	return &c, nil
}

func (s *Store) CreateCredential(ctx context.Context, c *Credential) error {
	c.ID = primitive.NewObjectID().Hex()
	c.CreatedAt, c.UpdatedAt = time.Now(), time.Now()
	if c.Attachments == nil {
		c.Attachments = []CredAttachment{}
	}
	_, err := s.credentials.InsertOne(ctx, c)
	return err
}

func (s *Store) UpdateCredential(ctx context.Context, c *Credential) error {
	old, err := s.GetCredential(ctx, c.ID)
	if err != nil || old == nil {
		if err == nil {
			err = mongo.ErrNoDocuments
		}
		return err
	}
	c.CreatedAt, c.UpdatedAt = old.CreatedAt, time.Now()
	_, err = s.credentials.ReplaceOne(ctx, bson.M{"_id": c.ID}, c)
	return err
}

// PatchCredentialAttachments 仅更新附件数组（上传/删除附件时用，避免覆盖其他字段）。
func (s *Store) PatchCredentialAttachments(ctx context.Context, id string, atts []CredAttachment) error {
	if atts == nil {
		atts = []CredAttachment{}
	}
	_, err := s.credentials.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set": bson.M{"attachments": atts, "updatedAt": time.Now()},
	})
	return err
}

func (s *Store) DeleteCredential(ctx context.Context, id string) error {
	_, err := s.credentials.DeleteOne(ctx, bson.M{"_id": id})
	return err
}

func (s *Store) GetCredOptions(ctx context.Context) (*CredOptions, error) {
	var o CredOptions
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "cred_options"}).Decode(&o)
	if err == mongo.ErrNoDocuments {
		return &CredOptions{
			Categories:   []string{"个人", "公司"},
			AccountTypes: []string{"邮箱", "数据库", "系统", "其他"},
		}, nil
	}
	if err != nil {
		return nil, err
	}
	if o.Categories == nil {
		o.Categories = []string{}
	}
	if o.AccountTypes == nil {
		o.AccountTypes = []string{}
	}
	return &o, nil
}

func (s *Store) SaveCredOptions(ctx context.Context, o *CredOptions) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "cred_options"},
		bson.M{"$set": o}, options.Update().SetUpsert(true))
	return err
}
