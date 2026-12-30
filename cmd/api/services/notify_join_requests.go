package services

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/joinrequest"
)

// notifyingJoinRequestService avisa al entrenador cuando alguien pide entrar a su
// equipo, y al corredor cuando le responden.
type notifyingJoinRequestService struct {
	JoinRequestServiceInterface
	notifier       *Notifier
	joinRequestDao daos.JoinRequestDaoInterface
	teamDao        daos.TeamDaoInterface
}

func WithJoinRequestNotices(inner JoinRequestServiceInterface, notifier *Notifier, joinRequestDao daos.JoinRequestDaoInterface, teamDao daos.TeamDaoInterface) JoinRequestServiceInterface {
	return &notifyingJoinRequestService{JoinRequestServiceInterface: inner, notifier: notifier, joinRequestDao: joinRequestDao, teamDao: teamDao}
}

func (s *notifyingJoinRequestService) Create(ctx *gin.Context, teamID, runnerID int64) (*joinrequest.JoinRequestResponse, error) {
	response, err := s.JoinRequestServiceInterface.Create(ctx, teamID, runnerID)
	if err != nil {
		return response, err
	}
	s.notifier.Run("JoinRequestNotice", func() {
		team, err := s.teamDao.FindByID(nil, teamID)
		if err != nil || team == nil {
			return
		}
		name := response.RunnerName
		if name == "" {
			name = "Alguien"
		}
		s.notifier.Send([]int64{team.OwnerID}, Notice{
			Type: "join_request_received", Title: "Quieren entrar a tu equipo",
			Body: fmt.Sprintf("%s pidió sumarse a %s.", name, team.Name), Route: fmt.Sprintf("/teams/%d?tab=corredores", teamID),
		})
	})
	return response, nil
}

func (s *notifyingJoinRequestService) Accept(ctx *gin.Context, requestID, callerID int64) error {
	if err := s.JoinRequestServiceInterface.Accept(ctx, requestID, callerID); err != nil {
		return err
	}
	s.answered(requestID, func(team string, teamID int64) Notice {
		return Notice{Type: "join_request_accepted", Title: "Ya sos parte del equipo", Body: fmt.Sprintf("%s aceptó tu solicitud.", team), Route: fmt.Sprintf("/teams/%d", teamID)}
	})
	return nil
}

func (s *notifyingJoinRequestService) Reject(ctx *gin.Context, requestID, callerID int64) error {
	if err := s.JoinRequestServiceInterface.Reject(ctx, requestID, callerID); err != nil {
		return err
	}
	s.answered(requestID, func(team string, _ int64) Notice {
		return Notice{Type: "join_request_rejected", Title: "Solicitud rechazada", Body: fmt.Sprintf("%s no aceptó tu solicitud.", team), Route: "/teams/search"}
	})
	return nil
}

func (s *notifyingJoinRequestService) answered(requestID int64, build func(team string, teamID int64) Notice) {
	s.notifier.Run("JoinRequestNotice", func() {
		request, err := s.joinRequestDao.FindByID(nil, requestID)
		if err != nil || request == nil {
			return
		}
		team, err := s.teamDao.FindByID(nil, request.TeamID)
		if err != nil || team == nil {
			return
		}
		s.notifier.Send([]int64{request.RunnerID}, build(team.Name, team.ID))
	})
}
