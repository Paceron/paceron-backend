package daos

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// NotificationDaoInterface guarda y lee el centro de notificaciones.
type NotificationDaoInterface interface {
	InsertMany(rows []dbs.Notification) error
	// RefreshUnread pisa el aviso sin leer más reciente de (tipo, source_key) de
	// cada usuario, si es posterior a since, y devuelve a quiénes les alcanzó.
	RefreshUnread(userIDs []int64, row dbs.Notification, since time.Time) ([]int64, error)
	List(userID int64, role string, limit, offset int) ([]dbs.Notification, error)
	UnreadByRole(userID int64) (map[string]int64, error)
	// MarkRead marca los ids dados, o todos los del rol si no hay ids.
	MarkRead(userID int64, ids []int64, role string, at time.Time) (int64, error)
	DeleteBefore(date time.Time) (int64, error)
}

type notificationDao struct{ DB *gorm.DB }

func NewNotificationDao(database *gorm.DB) NotificationDaoInterface {
	return &notificationDao{DB: database}
}

func (d *notificationDao) InsertMany(rows []dbs.Notification) error {
	if len(rows) == 0 {
		return nil
	}
	if err := d.DB.CreateInBatches(&rows, 200).Error; err != nil {
		return fmt.Errorf("error inserting notifications: %w", err)
	}
	return nil
}

func (d *notificationDao) RefreshUnread(userIDs []int64, row dbs.Notification, since time.Time) ([]int64, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var refreshed []int64
	err := d.DB.Raw(`
UPDATE notifications n SET title = ?, body = ?, route = ?, created_at = ?
WHERE n.id IN (
  SELECT DISTINCT ON (user_id) id FROM notifications
  WHERE user_id IN ? AND type = ? AND source_key = ? AND read_at IS NULL AND created_at >= ?
  ORDER BY user_id, created_at DESC
)
RETURNING n.user_id`,
		row.Title, row.Body, row.Route, row.CreatedAt, userIDs, row.Type, row.SourceKey, since).Scan(&refreshed).Error
	if err != nil {
		return nil, fmt.Errorf("error refreshing notifications: %w", err)
	}
	return refreshed, nil
}

// forRole deja los avisos del rol y los que no son de ninguno.
func forRole(q *gorm.DB, role string) *gorm.DB {
	if role == "" {
		return q
	}
	return q.Where("role IN ?", []string{role, ""})
}

func (d *notificationDao) List(userID int64, role string, limit, offset int) ([]dbs.Notification, error) {
	var rows []dbs.Notification
	err := forRole(d.DB.Where("user_id = ?", userID), role).
		Order("created_at DESC, id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("error listing notifications: %w", err)
	}
	return rows, nil
}

func (d *notificationDao) UnreadByRole(userID int64) (map[string]int64, error) {
	var rows []struct {
		Role  string
		Total int64
	}
	err := d.DB.Model(&dbs.Notification{}).Select("role, count(*) AS total").
		Where("user_id = ? AND read_at IS NULL", userID).Group("role").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("error counting notifications: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Role] = r.Total
	}
	return out, nil
}

func (d *notificationDao) MarkRead(userID int64, ids []int64, role string, at time.Time) (int64, error) {
	q := d.DB.Model(&dbs.Notification{}).Where("user_id = ? AND read_at IS NULL", userID)
	if len(ids) > 0 {
		q = q.Where("id IN ?", ids)
	} else {
		q = forRole(q, role)
	}
	result := q.Update("read_at", at)
	if result.Error != nil {
		return 0, fmt.Errorf("error marking notifications as read: %w", result.Error)
	}
	return result.RowsAffected, nil
}

func (d *notificationDao) DeleteBefore(date time.Time) (int64, error) {
	result := d.DB.Where("created_at < ?", date).Delete(&dbs.Notification{})
	if result.Error != nil {
		return 0, fmt.Errorf("error purging notifications: %w", result.Error)
	}
	return result.RowsAffected, nil
}
