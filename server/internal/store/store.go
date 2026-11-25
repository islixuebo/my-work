package store

import (
	"context"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type IssueDoc struct {
	Key            string         `bson:"key" json:"key"`
	Project        string         `bson:"project" json:"project"`
	Summary        string         `bson:"summary" json:"summary"`
	Type           string         `bson:"type" json:"type"`
	Status         string         `bson:"status" json:"status"`
	StatusCategory string         `bson:"statusCategory" json:"statusCategory"`
	Priority       string         `bson:"priority" json:"priority"`
	Assignee       string         `bson:"assignee" json:"assignee"`
	Reporter       string         `bson:"reporter" json:"reporter"`
	Duedate        string         `bson:"duedate" json:"duedate"`
	DeliveryDate   string         `bson:"deliveryDate" json:"deliveryDate"`
	ParentKey      string         `bson:"parentKey" json:"parentKey"`
	EpicKey        string         `bson:"epicKey" json:"epicKey"`
	SprintID       int            `bson:"sprintId" json:"sprintId"`
	System         string         `bson:"system" json:"system"`
	Version        string         `bson:"version" json:"version"`
	Raw            map[string]any `bson:"raw,omitempty" json:"-"` // JIRA 完整 fields，仅内部用，不序列化到 API
}

type Baseline struct {
	SprintID   int        `bson:"sprintId" json:"sprintId"`
	SprintName string     `bson:"sprintName" json:"sprintName"`
	CapturedAt time.Time  `bson:"capturedAt" json:"capturedAt"`
	IssueCount int        `bson:"issueCount" json:"issueCount"`
	Issues     []IssueDoc `bson:"issues" json:"issues"`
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
	baselines   *mongo.Collection
	focus       *mongo.Collection
	jiraConfig  *mongo.Collection
	issueCache  *mongo.Collection
	meetings    *mongo.Collection
	aiAccounts  *mongo.Collection
	aiPeople    *mongo.Collection
	aiLinks     *mongo.Collection
	aiUsages    *mongo.Collection
	aiLogs      *mongo.Collection
	releases    *mongo.Collection
	users       *mongo.Collection
	aiOutputs   *mongo.Collection
	credentials *mongo.Collection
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
		baselines:   db.Collection("baselines"),
		focus:       db.Collection("focus_tasks"),
		jiraConfig:  db.Collection("app_config"),
		issueCache:  db.Collection("issue_cache"),
		meetings:    db.Collection("meetings"),
		aiAccounts:  db.Collection("ai_accounts"),
		aiPeople:    db.Collection("ai_people"),
		aiLinks:     db.Collection("ai_links"),
		aiUsages:    db.Collection("ai_usages"),
		aiLogs:      db.Collection("ai_logs"),
		releases:    db.Collection("releases"),
		users:       db.Collection("users"),
		aiOutputs:   db.Collection("ai_outputs"),
		credentials: db.Collection("credentials"),
	}
	_, _ = s.baselines.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"sprintId", 1}, {"capturedAt", -1}},
	})
	_, _ = s.focus.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{"key", 1}}, Options: options.Index().SetUnique(true),
	})
	s.initAIIndexes(ctx)
	s.initUserIndexes(ctx)
	if err := s.SeedAIAccounts(ctx); err != nil {
		log.Printf("警告: AI 账号种子导入失败: %v", err)
	}
	return s, nil
}

func (s *Store) SaveBaseline(ctx context.Context, b *Baseline) error {
	_, err := s.baselines.InsertOne(ctx, b)
	return err
}

// PruneBaselines 删除某 Sprint 在指定时间之前的历史基线（只保留最新一条）。
func (s *Store) PruneBaselines(ctx context.Context, sprintID int, before time.Time) error {
	_, err := s.baselines.DeleteMany(ctx, bson.M{
		"sprintId":   sprintID,
		"capturedAt": bson.M{"$lt": before},
	})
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

// RelatedProject 是单个项目的「与我相关」过滤配置：状态集合 / 报告人 / 经办人，任一命中即相关。
type RelatedProject struct {
	Project  string   `bson:"project"  json:"project"`
	Statuses []string `bson:"statuses" json:"statuses"`
	Reporter string   `bson:"reporter" json:"reporter"`
	Assignee string   `bson:"assignee" json:"assignee"`
}

// GetRelatedConfig / SaveRelatedConfig：「与我相关」配置，单条记录 _id=related。
func (s *Store) GetRelatedConfig(ctx context.Context) ([]RelatedProject, error) {
	var doc struct {
		Projects []RelatedProject `bson:"projects"`
	}
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "related"}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return doc.Projects, err
}

func (s *Store) SaveRelatedConfig(ctx context.Context, projects []RelatedProject) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "related"},
		bson.M{"$set": bson.M{"projects": projects}}, options.Update().SetUpsert(true))
	return err
}

// GetRelatedIssues 按「与我相关」配置查大表（各条件任一命中，$or 聚合）。
func (s *Store) GetRelatedIssues(ctx context.Context, projects []RelatedProject) ([]IssueDoc, error) {
	conds := make([]bson.M, 0, 8)
	for _, p := range projects {
		if len(p.Statuses) > 0 {
			conds = append(conds, bson.M{"project": p.Project, "status": bson.M{"$in": p.Statuses}})
		}
		if p.Reporter != "" {
			conds = append(conds, bson.M{"project": p.Project, "reporter": p.Reporter})
		}
		if p.Assignee != "" {
			conds = append(conds, bson.M{"project": p.Project, "assignee": p.Assignee})
		}
	}
	if len(conds) == 0 {
		return []IssueDoc{}, nil
	}
	cur, err := s.issueCache.Find(ctx, bson.M{"$or": conds})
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

// GetIssuesByUser 返回大表中经办人或报告人是给定用户的全部任务（跨项目，「我的任务」用）。
func (s *Store) GetIssuesByUser(ctx context.Context, user string) ([]IssueDoc, error) {
	cur, err := s.issueCache.Find(ctx, bson.M{"$or": []bson.M{
		{"assignee": user}, {"reporter": user},
	}})
	if err != nil {
		return nil, err
	}
	var docs []IssueDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}

// GetProjectsMap / SaveProjectsMap：项目 key→中文名 缓存（_id=projects），JIRA 不可用时兜底。
func (s *Store) GetProjectsMap(ctx context.Context) (map[string]string, error) {
	var doc struct {
		Projects map[string]string `bson:"projects"`
	}
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "projects"}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return doc.Projects, err
}

func (s *Store) SaveProjectsMap(ctx context.Context, projects map[string]string) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "projects"},
		bson.M{"$set": bson.M{"projects": projects}}, options.Update().SetUpsert(true))
	return err
}

// GetExcludedProjects / SaveExcludedProjects：排除的项目 key 列表（_id=excluded），「我的任务」不展示。
func (s *Store) GetExcludedProjects(ctx context.Context) ([]string, error) {
	var doc struct {
		Projects []string `bson:"projects"`
	}
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "excluded"}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return doc.Projects, err
}

func (s *Store) SaveExcludedProjects(ctx context.Context, projects []string) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "excluded"},
		bson.M{"$set": bson.M{"projects": projects}}, options.Update().SetUpsert(true))
	return err
}

// GetMyselfName / SaveMyselfName：当前用户 displayName 缓存（_id=myself），JIRA 不可用时兜底。
func (s *Store) GetMyselfName(ctx context.Context) (string, error) {
	var doc struct {
		Name string `bson:"name"`
	}
	err := s.jiraConfig.FindOne(ctx, bson.M{"_id": "myself"}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return "", nil
	}
	return doc.Name, err
}

func (s *Store) SaveMyselfName(ctx context.Context, name string) error {
	_, err := s.jiraConfig.UpdateOne(ctx, bson.M{"_id": "myself"},
		bson.M{"$set": bson.M{"name": name}}, options.Update().SetUpsert(true))
	return err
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

// Meeting 是一场会议记录（要点 + AI 生成的可编辑纪要）。
type Meeting struct {
	ID        string    `bson:"_id" json:"id"`
	Title     string    `bson:"title" json:"title"`
	MetAt     string    `bson:"metAt" json:"metAt"`
	Attendees string    `bson:"attendees" json:"attendees"`
	Notes     string    `bson:"notes" json:"notes"`
	Minutes   string    `bson:"minutes" json:"minutes"`
	IssueKeys []string  `bson:"issueKeys" json:"issueKeys"` // 关联的 JIRA 任务 key
	CreatedAt time.Time `bson:"createdAt" json:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt" json:"updatedAt"`
}

// CreateMeeting 新建会议（生成 ID 与时间）。
func (s *Store) CreateMeeting(ctx context.Context, m *Meeting) error {
	if m.ID == "" {
		m.ID = primitive.NewObjectID().Hex()
	}
	now := time.Now()
	m.CreatedAt, m.UpdatedAt = now, now
	_, err := s.meetings.InsertOne(ctx, m)
	return err
}

// ListMeetings 全部会议，按会议时间倒序（无时间的按创建时间排后面）。
func (s *Store) ListMeetings(ctx context.Context) ([]Meeting, error) {
	opts := options.Find().SetSort(bson.D{{"metAt", -1}, {"createdAt", -1}})
	cur, err := s.meetings.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	ms := []Meeting{}
	if err := cur.All(ctx, &ms); err != nil {
		return nil, err
	}
	return ms, nil
}

// GetMeeting 按 ID 取会议。
func (s *Store) GetMeeting(ctx context.Context, id string) (*Meeting, error) {
	var m Meeting
	err := s.meetings.FindOne(ctx, bson.M{"_id": id}).Decode(&m)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	return &m, err
}

// UpdateMeeting 更新会议（保留 createdAt）。
func (s *Store) UpdateMeeting(ctx context.Context, m *Meeting) error {
	old, err := s.GetMeeting(ctx, m.ID)
	if err != nil {
		return err
	}
	if old == nil {
		return mongo.ErrNoDocuments
	}
	m.CreatedAt = old.CreatedAt
	m.IssueKeys = old.IssueKeys // 关联由任务弹窗维护，会议编辑不覆盖
	m.UpdatedAt = time.Now()
	_, err = s.meetings.ReplaceOne(ctx, bson.M{"_id": m.ID}, m)
	return err
}

// DeleteMeeting 删除会议。
func (s *Store) DeleteMeeting(ctx context.Context, id string) error {
	_, err := s.meetings.DeleteOne(ctx, bson.M{"_id": id})
	return err
}

// MeetingsByIssue 返回关联了某 JIRA 任务的会议（数组字段匹配）。
func (s *Store) MeetingsByIssue(ctx context.Context, issueKey string) ([]Meeting, error) {
	opts := options.Find().SetSort(bson.D{{"metAt", -1}, {"createdAt", -1}})
	cur, err := s.meetings.Find(ctx, bson.M{"issueKeys": issueKey}, opts)
	if err != nil {
		return nil, err
	}
	ms := []Meeting{}
	if err := cur.All(ctx, &ms); err != nil {
		return nil, err
	}
	return ms, nil
}

// LinkMeetingIssue 给会议添加一个关联任务（去重，兼容旧文档无 issueKeys 字段）。
func (s *Store) LinkMeetingIssue(ctx context.Context, meetingID, issueKey string) error {
	pipeline := []bson.M{{"$set": bson.M{
		"issueKeys": bson.M{"$cond": []any{
			bson.M{"$isArray": "$issueKeys"},
			bson.M{"$setUnion": []any{"$issueKeys", []string{issueKey}}},
			[]string{issueKey},
		}},
		"updatedAt": time.Now(),
	}}}
	_, err := s.meetings.UpdateOne(ctx, bson.M{"_id": meetingID}, pipeline)
	return err
}

// UnlinkMeetingIssue 移除会议的一个关联任务（兼容旧文档无 issueKeys 字段）。
func (s *Store) UnlinkMeetingIssue(ctx context.Context, meetingID, issueKey string) error {
	pipeline := []bson.M{{"$set": bson.M{
		"issueKeys": bson.M{"$cond": []any{
			bson.M{"$isArray": "$issueKeys"},
			bson.M{"$filter": bson.M{
				"input": "$issueKeys", "as": "k",
				"cond": bson.M{"$ne": []string{"$$k", issueKey}},
			}},
			[]string{},
		}},
		"updatedAt": time.Now(),
	}}}
	_, err := s.meetings.UpdateOne(ctx, bson.M{"_id": meetingID}, pipeline)
	return err
}
