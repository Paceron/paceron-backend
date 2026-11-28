package daos

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

type PlanActivityDaoInterface interface {
	FindByPlan(ctx *gin.Context, planID int64) ([]dbs.PlanActivity, error)
	// FindByPlanIDs son los días de varios planes en una sola query —
	// el orden (plan_id, sequence_no, position) replica el per-plan
	// FindByPlan para que el agrupado en memoria dé respuesta idéntica.
	FindByPlanIDs(ctx *gin.Context, planIDs []int64) ([]dbs.PlanActivity, error)
	ReplaceForPlan(ctx *gin.Context, planID int64, rows []dbs.PlanActivity) error
}

type planActivityDao struct {
	DB *gorm.DB
}

func NewPlanActivityDao(database *gorm.DB) PlanActivityDaoInterface {
	return &planActivityDao{DB: database}
}

// FindByPlan ordena por (sequence_no, position): sequence_no ya no es único
// por plan (design.md §7.5) — un mismo slot puede tener N actividades, y
// position decide el orden entre ellas dentro del slot.
func (d *planActivityDao) FindByPlan(ctx *gin.Context, planID int64) ([]dbs.PlanActivity, error) {
	var days []dbs.PlanActivity
	err := d.DB.Where("plan_id = ?", planID).Order("sequence_no, position").Find(&days).Error
	if err != nil {
		return nil, fmt.Errorf("error listing plan days: %w", err)
	}
	return days, nil
}

func (d *planActivityDao) FindByPlanIDs(ctx *gin.Context, planIDs []int64) ([]dbs.PlanActivity, error) {
	if len(planIDs) == 0 {
		return nil, nil
	}
	var days []dbs.PlanActivity
	err := d.DB.Where("plan_id IN ?", planIDs).Order("plan_id, sequence_no, position").Find(&days).Error
	if err != nil {
		return nil, fmt.Errorf("error listing plan days by plans: %w", err)
	}
	return days, nil
}

// ReplaceForPlan borra el set anterior y crea el nuevo en una transacción —
// mismo criterio que SessionExerciseDao.ReplaceForSession.
func (d *planActivityDao) ReplaceForPlan(ctx *gin.Context, planID int64, rows []dbs.PlanActivity) error {
	return d.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("plan_id = ?", planID).Delete(&dbs.PlanActivity{}).Error; err != nil {
			return fmt.Errorf("error clearing plan days: %w", err)
		}
		for i := range rows {
			rows[i].ID = 0
			rows[i].PlanID = planID
			if err := tx.Create(&rows[i]).Error; err != nil {
				return fmt.Errorf("error creating plan day: %w", err)
			}
		}
		return nil
	})
}
