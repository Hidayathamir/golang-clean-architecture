package cachekey

import "fmt"

func UserID(id int64) string {
	return fmt.Sprintf("user:%d", id)
}

func NotificationChannel(userID int64) string {
	return fmt.Sprintf("notif:user:%d", userID)
}

const NotificationChannelPattern = "notif:user:*"
