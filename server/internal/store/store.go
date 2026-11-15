package store

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type IssueDoc struct {
	Key            string `bson:"key"`
	Project        string `bson:"project"`
	Summary        string `bson:"summary"`
	Type           string `bson:"type"`
	Status         string `bson:"status"`
	StatusCategory string `bson:"statusCategory"`
	Priority       string `bson:"priority"`
	Assignee       string `bson:"assignee"`
	Duedate        string `bson:"duedate"`
	EpicKey        string `bson:"epicKey"`
	SprintID       int    `bson:"sprintId"`
}

type Baseline struct {
	SprintID   int        `bson:"sprintId"`
	SprintName string     `bson:"sprintName"`
	CapturedAt time.Time  `bson:"capturedAt"`
	IssueCount int        `bson:"issueCount"`
	Issues     []IssueDoc `bson:"issues"`
}

type Focus struct {
	Key       string    `bson:"key"`
	Note      string    `bson:"note"`
	CreatedAt time.Time `bson:"createdAt"`
}

// JiraConfig 是应用配置（JIRA 地址/PAT），单条记录 _id=jira。
type JiraConfig struct {
	BaseURL       string    `bson:"baseUrl"`
	PAT           string    `bson:"pat"`
	BrowseBaseURL string    `bson:"browseBaseUrl"`
	UpdatedAt     time.Time `bson:"updatedAt"`
}

// AIConfig 是 DeepSeek 配置（地址/Key/模型），单条记录 _id=deepseek。
type AIConfig struct {
	BaseURL   string    `bson:"baseUrl"`
	APIKey    string    `bson:"apiKey"`
	Model     string    `bson:"model"`
	UpdatedAt time.Time `bson:"updatedAt"`
}

// SyncState 是任务增量同步水位，单条记录 _id=issue_sync。
type SyncState struct {
	LastSyncedAt time.Time `bson:"lastSyncedAt"`
}

// SprintCache 是 Sprint 列表缓存（JSON），JIRA 不可用时兜底，单条记录 _id=sprints_cache。
type SprintCache struct {
	JSON string `bson:"json"`
}

type Store struct {
	baselines  *mongo.Collection
	focus      *mongo.Collection
	jiraConfig *mongo.Collection
	issueCache *mongo.Collection
}

func New(uri string) (*Store, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// 短 server-selection 超时：Mongo 不可用时快速失败降级，不阻塞启动（默认 30s 会卡死启动流程）。
	cli, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).
		SetServerSelectionTimeout(2*time.Second).SetConnectTimeout(2*time.Second))
	if err != nil {
		return nil, err
	}
	db := cli.Database("personal_workbench")
	s := &Store{
		baselines:  db.Collection("baselines"),
		focus:      db.Collection("focus_tasks"),
		jiraConfig: db.Collection("app_config"),
		issueCache: db.Collection("issue_cache"),
	}
	_, _ = s.baselines.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"sprintId", 1}, {"capturedAt", -1}},
	})
	_, _ = s.focus.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"key", 1}}, Options: options.Index().SetUnique(true),
	})
	return s, nil
}

func (s *Store) SaveBaseline(ctx context.Context, b *Baseline) error {
	_, err := s.baselines.InsertOne(ctx, b)
	return err
}

func (s *Store) LatestBaseline(ctx context.Context, sprintID int) (*Baseline, error) {
	var b Baseline
	err := s.baselines.FindOne(ctx, bson.M{"sprintId": sprintID},
		options.FindOne().SetSort(bson.D{{"capturedAt", -1}})).Decode(&b)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Store) SetFocus(ctx context.Context, key, note string) error {
	_, err := s.focus.UpdateOne(ctx,
		bson.M{"key": key},
		bson.M{"$set": Focus{Key: key, Note: note, CreatedAt: time.Now()}},
		options.Update().SetUpsert(true))
	return err
}

func (s *Store) RemoveFocus(ctx context.Context, key string) error {
	_, err := s.focus.DeleteOne(ctx, bson.M{"key": key})
	return err
}

func (s *Store) FocusKeys(ctx context.Context) ([]string, error) {
	cur, err := s.focus.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var fs []Focus
	if err := cur.All(ctx, &fs); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Key)
	}
	return out, nil
}

func (s *Store) GetJiraConfig(ctx context.Context) (*JiraConfig, error) {
	var c JiraConfig
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "jira"}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) SaveJiraConfig(ctx context.Context, c *JiraConfig) error {
	c.UpdatedAt = time.Now()
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "jira"},
		bson.M{"$set": c}, options.Update().SetUpsert(true))
	return err
}

func (s *Store) GetAIConfig(ctx context.Context) (*AIConfig, error) {
	var c AIConfig
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "deepseek"}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) SaveAIConfig(ctx context.Context, c *AIConfig) error {
	c.UpdatedAt = time.Now()
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "deepseek"},
		bson.M{"$set": c}, options.Update().SetUpsert(true))
	return err
}

// GetSyncState 返回上次增量同步时间（零值=从未同步，需要全量）。
func (s *Store) GetSyncState(ctx context.Context) (time.Time, error) {
	var st SyncState
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "issue_sync"}).Decode(&st)
	if err == mongo.ErrNoDocuments {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return st.LastSyncedAt, nil
}

func (s *Store) SaveSyncState(ctx context.Context, t time.Time) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "issue_sync"},
		bson.M{"$set": SyncState{LastSyncedAt: t}}, options.Update().SetUpsert(true))
	return err
}

// UpsertIssues 按 key upsert 任务快照（增量合并；增量集小，逐条即可）。
func (s *Store) UpsertIssues(ctx context.Context, docs []IssueDoc) error {
	for _, d := range docs {
		if _, err := s.issueCache.UpdateOne(ctx, bson.M{"_id": d.Key},
			bson.M{"$set": d}, options.Update().SetUpsert(true)); err != nil {
			return err
		}
	}
	return nil
}

// GetIssuesBySprint 返回快照中属于某 Sprint 的全部任务。
func (s *Store) GetIssuesBySprint(ctx context.Context, sprintID int) ([]IssueDoc, error) {
	cur, err := s.issueCache.Find(ctx, bson.M{"sprintId": sprintID})
	if err != nil {
		return nil, err
	}
	var docs []IssueDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}

// GetIssuesByProjectAndStatus 返回快照中某项目某状态的全部任务。
func (s *Store) GetIssuesByProjectAndStatus(ctx context.Context, project, status string) ([]IssueDoc, error) {
	cur, err := s.issueCache.Find(ctx, bson.M{"project": project, "status": status})
	if err != nil {
		return nil, err
	}
	var docs []IssueDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}

// GetIssuesByProject 返回快照中某项目的全部任务。
func (s *Store) GetIssuesByProject(ctx context.Context, project string) ([]IssueDoc, error) {
	cur, err := s.issueCache.Find(ctx, bson.M{"project": project})
	if err != nil {
		return nil, err
	}
	var docs []IssueDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}

// GetIssuesByKeys 按 key 批量取快照任务（重点关注详情等场景）。
func (s *Store) GetIssuesByKeys(ctx context.Context, keys []string) ([]IssueDoc, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	cur, err := s.issueCache.Find(ctx, bson.M{"_id": bson.M{"$in": keys}})
	if err != nil {
		return nil, err
	}
	var docs []IssueDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}

// CountIssuesBySprint 快照中某 Sprint 的任务数。
func (s *Store) CountIssuesBySprint(ctx context.Context, sprintID int) (int64, error) {
	return s.issueCache.CountDocuments(ctx, bson.M{"sprintId": sprintID})
}

// GetSprintCache / SaveSprintCache：Sprint 列表的持久化兜底（JSON 字符串）。
func (s *Store) GetSprintCache(ctx context.Context) (string, error) {
	var c SprintCache
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "sprints_cache"}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return "", nil
	}
	return c.JSON, err
}

func (s *Store) SaveSprintCache(ctx context.Context, jsonStr string) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "sprints_cache"},
		bson.M{"$set": SprintCache{JSON: jsonStr}}, options.Update().SetUpsert(true))
	return err
}
