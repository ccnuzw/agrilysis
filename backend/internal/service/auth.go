package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
)

const (
	// minUsernameLen 是最短登录名。
	minUsernameLen = 3
	// maxUsernameLen 是最长登录名。
	maxUsernameLen = 32
	// minPasswordLen 是最短密码（按字符）。
	minPasswordLen = 8
	// maxPasswordLen 是最长密码（按字符）。
	maxPasswordLen = 64
	// maxNicknameLen 是昵称最长字符数。
	maxNicknameLen = 32
	// maxPasswordBytes 是 bcrypt 的硬上限：超过 72 字节它会直接报错，
	// 而中文一个字占 3 字节，所以必须按字节再判一次，不能只数字符。
	maxPasswordBytes = 72
	// maxEmailLen 是邮箱最长字符数。
	maxEmailLen = 254
	// tempPasswordLen 是管理员建号 / 重置密码时生成的临时密码长度。
	tempPasswordLen = 16
)

// UserRepository 是认证所需的数据能力，由 service 声明（A2）。
type UserRepository interface {
	// Create 插入用户，重名返回 model.ErrConflict，邮箱重复返回 model.ErrEmailTaken。
	// allowBootstrap 为 true 时允许空库首个用户提升为超管。
	Create(ctx context.Context, u *model.User, audit *model.UserAuditLog, allowBootstrap bool) error
	// CountUsers 返回用户总数，用于判断是否处于首次部署。
	CountUsers(ctx context.Context) (int64, error)
	// GetByUsername 按登录名查用户，不存在返回 model.ErrNotFound。
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	// GetByID 按主键查用户，不存在返回 model.ErrNotFound。
	GetByID(ctx context.Context, id uint64) (*model.User, error)
	// TouchLogin 刷新最后登录时间。
	TouchLogin(ctx context.Context, id uint64, at time.Time) error
}

// RegistrationSettings 是注册策略的读取能力。
type RegistrationSettings interface {
	// GetRegistrationMode 返回 closed / open / review。
	GetRegistrationMode(ctx context.Context) (string, error)
}

// Limiter 是登录/注册按用户名限流所需的能力，与 pkg/ratelimit.Limiter 同形。
type Limiter interface {
	Allow(ctx context.Context, key string) (bool, time.Duration, error)
}

// AuthOptions 是签发令牌所需的参数。
type AuthOptions struct {
	// Secret 是 HS256 密钥，至少 32 字节。
	Secret string
	// TTL 是令牌有效期。
	TTL time.Duration
	// Issuer 是本系统的签发者标识。
	Issuer string
	// Limiter 可选：按用户名限制登录/注册尝试次数。
	Limiter Limiter
}

// LoginResult 是注册 / 登录成功后返回的数据。
type LoginResult struct {
	// Token 是访问令牌，前端放进 Authorization: Bearer。
	Token string `json:"token"`
	// ExpiresAt 是过期时间，前端可据此提前续期。
	ExpiresAt time.Time `json:"expires_at"`
	// User 是登录用户（不含密码哈希）。
	User *model.User `json:"user"`
}

// RegisterResult 是注册结果；review 模式下 Pending 为 true 且不发令牌。
type RegisterResult struct {
	// Token 是访问令牌；pending 时为空。
	Token string `json:"token,omitempty"`
	// ExpiresAt 是过期时间；pending 时为零值。
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	// User 是创建出来的用户。
	User *model.User `json:"user"`
	// Pending 表示账号进入待审核，不能立即登录。
	Pending bool `json:"pending"`
}

// AuthService 负责注册、登录与令牌签发。
type AuthService struct {
	users    UserRepository
	settings RegistrationSettings
	opts     AuthOptions
	audits   AuditWriter
}

// NewAuthService 构造认证服务；audits 可选，为 nil 时不写登录审计。
func NewAuthService(users UserRepository, settings RegistrationSettings, opts AuthOptions, audits ...AuditWriter) *AuthService {
	svc := &AuthService{users: users, settings: settings, opts: opts}
	if len(audits) > 0 {
		svc.audits = audits[0]
	}
	return svc
}

// Register 注册并直接签发令牌。
//
// 注册即登录，少一次往返；重名靠数据库唯一索引兜底，不靠「先查再插」——
// 那样在并发下会漏。空库（bootstrap）忽略注册策略，第一个用户成为超管。
func (s *AuthService) Register(ctx context.Context, username, email, password, nickname string, metas ...RequestMeta) (*RegisterResult, error) {
	meta := firstRequestMeta(metas)
	name, mail, nick, err := validateRegistration(username, email, password, nickname)
	if err != nil {
		return nil, err
	}
	if err := checkLimit(ctx, s.opts.Limiter, "auth:register:"+name); err != nil {
		return nil, err
	}
	mode, bootstrap, err := s.registrationMode(ctx)
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("生成密码哈希失败: %w", err)
	}
	status := model.UserStatusActive
	if !bootstrap && mode == model.RegistrationReview {
		status = model.UserStatusPending
	}
	u := &model.User{
		Username:     name,
		PasswordHash: string(hash),
		Nickname:     nick,
		Email:        mail,
		Status:       status,
		Role:         model.RoleUser,
		TokenVersion: 1,
	}
	registerSpec, _ := model.AuditSpec(model.AuditUserRegister)
	audit := &model.UserAuditLog{
		ActorName:  name,
		Module:     registerSpec.Module,
		Action:     model.AuditUserRegister,
		Severity:   registerSpec.Severity,
		TargetType: registerSpec.TargetType,
		TargetName: name,
		Result:     model.AuditResultSuccess,
		IP:         meta.IP,
		UserAgent:  meta.UserAgent,
		RequestID:  meta.RequestID,
		Detail:     auditDetail(map[string]any{"mode": mode, "status": status}),
	}
	if err := s.users.Create(ctx, u, audit, true); err != nil {
		if errors.Is(err, model.ErrEmailTaken) {
			return nil, errcode.ErrEmailTaken
		}
		if errors.Is(err, model.ErrConflict) {
			return nil, errcode.ErrUsernameTaken
		}
		return nil, err
	}
	if status == model.UserStatusPending {
		// 待审核账号不发令牌，避免前端拿着一个不能用的会话。
		return &RegisterResult{User: u, Pending: true}, nil
	}
	login, err := s.issue(u)
	if err != nil {
		return nil, err
	}
	return &RegisterResult{Token: login.Token, ExpiresAt: &login.ExpiresAt, User: login.User}, nil
}

// validateRegistration 校验注册输入并返回规范化后的用户名、邮箱与昵称。
func validateRegistration(username, email, password, nickname string) (string, string, string, error) {
	name := normalizeUsername(username)
	if err := validateUsername(name); err != nil {
		return "", "", "", errcode.ErrBadRequest.WithMsg(err.Error())
	}
	mail, err := normalizeEmail(email)
	if err != nil {
		return "", "", "", err
	}
	if err := validatePassword(password); err != nil {
		return "", "", "", errcode.ErrWeakPassword.WithMsg(err.Error())
	}
	if strings.EqualFold(password, name) {
		return "", "", "", errcode.ErrWeakPassword.WithMsg("密码不能与用户名相同")
	}
	nick := strings.TrimSpace(nickname)
	if len([]rune(nick)) > maxNicknameLen {
		return "", "", "", errcode.ErrBadRequest.WithMsg("昵称不能超过 32 个字符")
	}
	return name, mail, nick, nil
}

// registrationMode 返回当前注册策略与是否处于首次部署。
//
// 空库忽略策略：否则全新环境会因为默认关闭而无法创建第一个超管。
func (s *AuthService) registrationMode(ctx context.Context) (string, bool, error) {
	count, err := s.users.CountUsers(ctx)
	if err != nil {
		return "", false, err
	}
	if count == 0 {
		return model.RegistrationOpen, true, nil
	}
	mode, err := s.settings.GetRegistrationMode(ctx)
	if err != nil {
		return "", false, err
	}
	if mode == model.RegistrationClosed {
		return "", false, errcode.ErrRegistrationClosed
	}
	return mode, false, nil
}

// Login 校验凭证并签发令牌。
//
// 用户不存在与密码错误返回同一个错误：区分它们等于告诉攻击者「这个账号存在」。
func (s *AuthService) Login(ctx context.Context, username, password string, metas ...RequestMeta) (*LoginResult, error) {
	meta := firstRequestMeta(metas)
	name := normalizeUsername(username)
	if err := checkLimit(ctx, s.opts.Limiter, "auth:login:"+name); err != nil {
		return nil, err
	}
	u, err := s.users.GetByUsername(ctx, name)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			s.recordAuthEvent(ctx, meta, 0, name, "", model.AuditAuthLoginFailed, model.AuditResultFailure, errcode.ErrInvalidCredentials.Code, errcode.ErrInvalidCredentials.Msg)
			return nil, errcode.ErrInvalidCredentials
		}
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		s.recordAuthEvent(ctx, meta, u.ID, u.Username, u.Role, model.AuditAuthLoginFailed, model.AuditResultFailure, errcode.ErrInvalidCredentials.Code, errcode.ErrInvalidCredentials.Msg)
		return nil, errcode.ErrInvalidCredentials
	}
	if u.Status == model.UserStatusPending {
		s.recordAuthEvent(ctx, meta, u.ID, u.Username, u.Role, model.AuditAuthLoginFailed, model.AuditResultFailure, errcode.ErrUserPending.Code, errcode.ErrUserPending.Msg)
		return nil, errcode.ErrUserPending
	}
	if u.Status != model.UserStatusActive {
		s.recordAuthEvent(ctx, meta, u.ID, u.Username, u.Role, model.AuditAuthLoginFailed, model.AuditResultFailure, errcode.ErrUserDisabled.Code, errcode.ErrUserDisabled.Msg)
		return nil, errcode.ErrUserDisabled
	}

	now := time.Now()
	// 登录成功是主流程，刷新登录时间失败不该把登录打回去，所以显式忽略。
	_ = s.users.TouchLogin(ctx, u.ID, now)
	u.LastLoginAt = &now
	login, err := s.issue(u)
	if err != nil {
		return nil, err
	}
	s.recordAuthEvent(ctx, meta, u.ID, u.Username, u.Role, model.AuditAuthLogin, model.AuditResultSuccess, 0, "")
	return login, nil
}

// recordAuthEvent 写登录成功/失败事件；写入失败只记日志，不影响登录结果。
func (s *AuthService) recordAuthEvent(ctx context.Context, meta RequestMeta, actorID uint64, actorName, actorRole, action, result string, code int, msg string) {
	if s.audits == nil {
		return
	}
	spec, _ := model.AuditSpec(action)
	entry := &model.AuditLog{
		ActorID:    actorID,
		ActorName:  actorName,
		ActorRole:  actorRole,
		Module:     spec.Module,
		Action:     action,
		Severity:   spec.Severity,
		TargetType: model.AuditTargetUser,
		TargetID:   actorID,
		TargetName: actorName,
		Result:     result,
		ErrorCode:  code,
		ErrorMsg:   msg,
		IP:         meta.IP,
		UserAgent:  meta.UserAgent,
		RequestID:  meta.RequestID,
		Detail:     "{}",
		Before:     "null",
		After:      "null",
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditWriteTimeout)
	defer cancel()
	if err := s.audits.Write(writeCtx, entry); err != nil {
		slog.Warn("写入登录审计失败", "request_id", meta.RequestID, "action", action, "err", err.Error())
	}
}

// Profile 取当前登录用户。
//
// 令牌里的用户已被删除时按未登录处理：令牌还“有效”，但它指向的人已经没有了。
func (s *AuthService) Profile(ctx context.Context, userID uint64) (*model.User, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrUnauthorized
		}
		return nil, err
	}
	return u, nil
}

// issue 按当前时间签发令牌。
func (s *AuthService) issue(u *model.User) (*LoginResult, error) {
	return issueToken(s.opts, u)
}

// issueToken 用给定参数为群众签发令牌；认证与改密码后重新签发共用这一处。
func issueToken(opts AuthOptions, u *model.User) (*LoginResult, error) {
	now := time.Now()
	claims := token.Claims{
		UserID:    u.ID,
		Username:  u.Username,
		Role:      u.Role,
		Version:   u.TokenVersion,
		Issuer:    opts.Issuer,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(opts.TTL).Unix(),
	}
	raw, err := token.Sign(opts.Secret, claims)
	if err != nil {
		return nil, fmt.Errorf("签发令牌失败: %w", err)
	}
	return &LoginResult{
		Token:     raw,
		ExpiresAt: time.Unix(claims.ExpiresAt, 0),
		User:      u,
	}, nil
}

// checkLimit 询问限流器是否放行；限流器不可用时放行，避免依赖故障挡住正常登录。
func checkLimit(ctx context.Context, limiter Limiter, key string) error {
	if limiter == nil {
		return nil
	}
	allowed, _, err := limiter.Allow(ctx, key)
	if err != nil || allowed {
		return nil
	}
	return errcode.ErrTooManyRequests
}

// normalizeUsername 统一成小写并去空白：登录名不区分大小写，避免「Admin」和「admin」是两个号。
func normalizeUsername(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// normalizeEmail 去空白、转小写并校验格式；空值或格式错返回参数错误。
func normalizeEmail(email string) (string, error) {
	mail := strings.ToLower(strings.TrimSpace(email))
	if mail == "" {
		return "", errcode.ErrBadRequest.WithMsg("请填写邮箱")
	}
	if len(mail) > maxEmailLen {
		return "", errcode.ErrBadRequest.WithMsg("邮箱不能超过 254 个字符")
	}
	// 简单的本地部分@域名.后缀校验：不做 RFC 全量解析，也不发验证邮件。
	at := strings.LastIndex(mail, "@")
	if at <= 0 || at == len(mail)-1 {
		return "", errcode.ErrBadRequest.WithMsg("邮箱格式不正确")
	}
	local, domain := mail[:at], mail[at+1:]
	if strings.ContainsAny(local, " \t\r\n") || strings.ContainsAny(domain, " \t\r\n") || !strings.Contains(domain, ".") {
		return "", errcode.ErrBadRequest.WithMsg("邮箱格式不正确")
	}
	parts := strings.Split(domain, ".")
	for _, part := range parts {
		if part == "" {
			return "", errcode.ErrBadRequest.WithMsg("邮箱格式不正确")
		}
	}
	return mail, nil
}

// validateUsername 校验登录名：长度与字符集。
//
// 只允许字母、数字、下划线：登录名会进日志与 URL，放开中文和特殊字符只会制造编码麻烦。
func validateUsername(name string) error {
	if len(name) < minUsernameLen || len(name) > maxUsernameLen {
		return fmt.Errorf("用户名长度需在 %d-%d 位之间", minUsernameLen, maxUsernameLen)
	}
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_'
		if !ok {
			return errors.New("用户名只能包含小写字母、数字和下划线")
		}
	}
	return nil
}

// validatePassword 校验密码：字符数 8-64，字节数不超过 bcrypt 上限。
func validatePassword(password string) error {
	if len([]rune(password)) < minPasswordLen || len([]rune(password)) > maxPasswordLen {
		return fmt.Errorf("密码长度需在 %d-%d 位之间", minPasswordLen, maxPasswordLen)
	}
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("密码过长（不能超过 %d 字节，中文一个字算 3 字节）", maxPasswordBytes)
	}
	return nil
}

// auditDetail 把变更摘要序列化成写库 JSON；失败时退化成空对象，不让审计拖垮业务。
func auditDetail(values map[string]any) string {
	raw, err := json.Marshal(values)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

// generateTempPassword 生成管理员建号/重置密码用的一次性密码。
func generateTempPassword() (string, error) {
	return secret.GeneratePassword(tempPasswordLen)
}

// RegistrationPolicy 是登录页展示注册入口所需的公开策略。
type RegistrationPolicy struct {
	// Mode 取 closed / open / review。
	Mode string `json:"mode"`
	// Bootstrap 表示库里还没有用户，允许创建第一个超管。
	Bootstrap bool `json:"bootstrap"`
}

// RegistrationPolicy 返回当前注册策略；空库按开放处理，提示前端显示首次部署说明。
func (s *AuthService) RegistrationPolicy(ctx context.Context) (*RegistrationPolicy, error) {
	count, err := s.users.CountUsers(ctx)
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return &RegistrationPolicy{Mode: model.RegistrationOpen, Bootstrap: true}, nil
	}
	mode, err := s.settings.GetRegistrationMode(ctx)
	if err != nil {
		return nil, err
	}
	return &RegistrationPolicy{Mode: mode}, nil
}
