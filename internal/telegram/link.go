package telegram

import "strings"

const linkTokenRedisKeyPrefix = "telegram:link:"

// BuildLinkTokenKey returns Redis key for one-time Telegram link token.
func BuildLinkTokenKey(linkToken string) string {
	return linkTokenRedisKeyPrefix + strings.TrimSpace(linkToken)
}
