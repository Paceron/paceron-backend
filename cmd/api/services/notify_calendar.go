package services

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/constants"
)

// calendarNoticeWindow junta los cambios de una misma tanda: armar el mes de un
// grupo son veinte escrituras y un solo aviso.
const calendarNoticeWindow = 6 * time.Hour

// notifyingCalendarService avisa a los corredores del grupo cuando cambia su
// calendario. Envuelve al servicio real para no mezclar los avisos con las
// transacciones: si la escritura falla, no hay aviso.
type notifyingCalendarService struct {
	CalendarServiceInterface
	notifier     *Notifier
	calendarDao  daos.GroupAssignmentDaoInterface
	groupDao     daos.GroupDaoInterface
	groupUserDao daos.GroupUserDaoInterface
}

func WithCalendarNotices(inner CalendarServiceInterface, notifier *Notifier, calendarDao daos.GroupAssignmentDaoInterface, groupDao daos.GroupDaoInterface, groupUserDao daos.GroupUserDaoInterface) CalendarServiceInterface {
	return &notifyingCalendarService{CalendarServiceInterface: inner, notifier: notifier, calendarDao: calendarDao, groupDao: groupDao, groupUserDao: groupUserDao}
}

// tell arma el aviso con el nombre del grupo y lo manda a sus corredores, sin
// contar a quien hizo el cambio.
func (s *notifyingCalendarService) tell(groupID, callerID int64, build func(groupName string) Notice) {
	s.notifier.Run("CalendarNotice", func() {
		group, err := s.groupDao.FindByID(nil, groupID)
		if err != nil || group == nil {
			return
		}
		members, err := s.groupUserDao.FindByGroupID(nil, groupID)
		if err != nil {
			return
		}
		ids := make([]int64, 0, len(members))
		for _, member := range members {
			ids = append(ids, member.UserID)
		}
		s.notifier.Send(withoutIDs(ids, []int64{callerID}), build(group.Name))
	})
}

func (s *notifyingCalendarService) changed(groupID, callerID int64) {
	s.tell(groupID, callerID, func(groupName string) Notice {
		return Notice{
			Type: "calendar_changed", Title: "Cambios en tu calendario",
			Body: fmt.Sprintf("Hay novedades en los entrenamientos de %s.", groupName), Route: "/calendar",
			SourceKey: fmt.Sprintf("group:%d", groupID), MergeWithin: calendarNoticeWindow,
		}
	})
}

func (s *notifyingCalendarService) CreateAssignment(ctx *gin.Context, groupID, callerID int64, req calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error) {
	response, err := s.CalendarServiceInterface.CreateAssignment(ctx, groupID, callerID, req)
	if err == nil {
		s.changed(groupID, callerID)
	}
	return response, err
}

func (s *notifyingCalendarService) UpdateAssignment(ctx *gin.Context, assignmentID, callerID int64, req calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error) {
	response, err := s.CalendarServiceInterface.UpdateAssignment(ctx, assignmentID, callerID, req)
	if err != nil || response == nil {
		return response, err
	}
	if response.Kind != string(constants.GroupCalendarDayKindCancelled) {
		s.changed(response.GroupID, callerID)
		return response, err
	}
	// Una cancelación va sola y siempre: es la que hace que alguien viaje de más.
	name, reason, date := "El entrenamiento", "", response.Date
	if response.SessionInstance != nil && response.SessionInstance.Name != "" {
		name = response.SessionInstance.Name
	}
	if response.CancelledReason != nil && *response.CancelledReason != "" {
		reason = " " + *response.CancelledReason
	}
	s.tell(response.GroupID, callerID, func(groupName string) Notice {
		return Notice{
			Type: "session_cancelled", Title: "Se canceló un entrenamiento",
			Body:  fmt.Sprintf("%s del %s, en %s.%s", name, shortNoticeDate(date), groupName, reason),
			Route: "/calendar?date=" + date, SourceKey: fmt.Sprintf("assignment:%d", assignmentID), MergeWithin: calendarNoticeWindow,
		}
	})
	return response, err
}

func (s *notifyingCalendarService) DeleteAssignment(ctx *gin.Context, assignmentID, callerID int64) error {
	existing, _ := s.calendarDao.GetByID(ctx, assignmentID)
	err := s.CalendarServiceInterface.DeleteAssignment(ctx, assignmentID, callerID)
	if err == nil && existing != nil {
		s.changed(existing.GroupID, callerID)
	}
	return err
}

func (s *notifyingCalendarService) ClearDay(ctx *gin.Context, groupID, callerID int64, date time.Time) error {
	err := s.CalendarServiceInterface.ClearDay(ctx, groupID, callerID, date)
	if err == nil {
		s.changed(groupID, callerID)
	}
	return err
}

func (s *notifyingCalendarService) Stamp(ctx *gin.Context, groupID, callerID int64, req calendar.StampRequest) (calendar.CalendarMutationResponse, error) {
	response, err := s.CalendarServiceInterface.Stamp(ctx, groupID, callerID, req)
	if err == nil {
		s.changed(groupID, callerID)
	}
	return response, err
}

func (s *notifyingCalendarService) Bulk(ctx *gin.Context, groupID, callerID int64, req calendar.BulkRequest) (calendar.CalendarMutationResponse, error) {
	response, err := s.CalendarServiceInterface.Bulk(ctx, groupID, callerID, req)
	if err == nil {
		s.changed(groupID, callerID)
	}
	return response, err
}

func (s *notifyingCalendarService) BulkClear(ctx *gin.Context, groupID, callerID int64, req calendar.BulkClearRequest) error {
	err := s.CalendarServiceInterface.BulkClear(ctx, groupID, callerID, req)
	if err == nil {
		s.changed(groupID, callerID)
	}
	return err
}

func (s *notifyingCalendarService) Shift(ctx *gin.Context, groupID, callerID int64, req calendar.ShiftRequest) (calendar.CalendarMutationResponse, error) {
	response, err := s.CalendarServiceInterface.Shift(ctx, groupID, callerID, req)
	if err == nil {
		s.changed(groupID, callerID)
	}
	return response, err
}

// shortNoticeDate pasa "2026-12-30" a "30/12".
func shortNoticeDate(iso string) string {
	date, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return date.Format("02/01")
}
