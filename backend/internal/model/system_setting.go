package model

import "time"

// 注册策略取值。
const (
	// RegistrationClosed 关闭自助注册，只有已有用户能登录。
	RegistrationClosed = "closed"
	// RegistrationOpen 开放注册，注册即登录。
	RegistrationOpen = "open"
	// RegistrationReview 开放注册，但新账号待审核。
	RegistrationReview = "review"
)

// RegistrationSettingKey 是注册策略在 system_settings 里的键。
const RegistrationSettingKey = "auth.registration"

// IsValidRegistrationMode 判断注册策略是否在允许的枚举内。
func IsValidRegistrationMode(mode string) bool {
	return mode == RegistrationClosed || mode == RegistrationOpen || mode == RegistrationReview
}

// SystemSetting 是运行时系统设置；Value 按 JSON 存。
type SystemSetting struct {
	// Key 是设置键，主键。
	Key string `gorm:"primaryKey;comment:设置键" json:"key"`
	// Value 是 JSON 值。
	Value string `gorm:"type:jsonb;comment:JSON 值" json:"value"`
	// UpdatedAt 是最近修改时间。
	UpdatedAt time.Time `gorm:"comment:最近修改时间" json:"updated_at"`
	// UpdatedBy 是最近修改者用户 ID。
	UpdatedBy uint64 `gorm:"comment:最近修改者用户 ID" json:"updated_by"`
}

// TableName 固定表名。
func (SystemSetting) TableName() string { return "system_settings" }
