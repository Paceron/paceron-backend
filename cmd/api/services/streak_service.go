package services

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/gamification"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/utils/gametime"
)

// StreakServiceInterface expone el cálculo exacto de rachas (design.md D2) y
// la computación de currents current-only que reutiliza el trigger de racha
// (design.md D3 evita duplicar la lógica del GET).
type StreakServiceInterface interface {
	GetStreaks(ctx *gin.Context, targetUserID int64, days int) (*gamification.StreaksResponse, error)
	// ComputeCurrentStreaks recalcula fresco los currents de ambas rachas con
	// el mismo path batch del GET (3 queries fijas; no consulta ni unseen ni
	// gamification_streak_state).
	ComputeCurrentStreaks(ctx *gin.Context, targetUserID int64) (strict, flexible int, err error)
	// ComputeSnapshot carga el histórico una sola vez y deriva current+best de
	// ambas rachas: el post-finish lo comparte el trigger y los logros (D7).
	ComputeSnapshot(ctx *gin.Context, targetUserID int64) (*StreakSnapshot, error)
}

// StreakSnapshot es el resumen fresco de rachas calculado una vez por finish.
// StrictBest/FlexibleBest cubren el histórico completo y no dependen del GET.
type StreakSnapshot struct {
	StrictCurrent   int
	FlexibleCurrent int
	StrictBest      int
	FlexibleBest    int
}

type streakService struct {
	dao daos.GamificationDAOInterface
}

func NewStreakService(dao daos.GamificationDAOInterface) StreakServiceInterface {
	return &streakService{dao: dao}
}

// streakData guarda el histórico crudo traído por las 3 queries batch, para
// mapear por día en Go. La key es la fecha YYYY-MM-DD en TZ Cordoba; assigned
// trae el ID de instancia por entrenamiento asignado (nil = training sin
// instancia, que no puede completarse nunca); finished es el set de instancias
// con runner session finished del usuario.
type streakData struct {
	assigned map[string][]*int64
	finished map[int64]struct{}
}

func (d *streakData) finishedCountFor(key string) (finished, total int) {
	for _, id := range d.assigned[key] {
		total++
		if id != nil {
			if _, ok := d.finished[*id]; ok {
				finished++
			}
		}
	}
	return finished, total
}

func (d *streakData) strictStatus(date time.Time) string {
	finished, total := d.finishedCountFor(date.Format("2006-01-02"))
	if total == 0 {
		return gamification.DayStatusSkipped
	}
	if finished == total {
		return gamification.DayStatusCompleted
	}
	return gamification.DayStatusFailed
}

func (d *streakData) flexibleStatus(date time.Time) string {
	finished, total := d.finishedCountFor(date.Format("2006-01-02"))
	if total == 0 {
		return gamification.DayStatusSkipped
	}
	if finished > 0 {
		return gamification.DayStatusCompleted
	}
	return gamification.DayStatusFailed
}

// streakHistory es el producto del path batch de 3 queries (memberships,
// días training, sesiones finished): data cruda por día + earliest del
// histórico. Lo comparte el GET (D2) y el trigger de racha (D3).
type streakHistory struct {
	data     *streakData
	earliest time.Time
}

// GetStreaks recalcula ambas rachas fresco del histórico (hoy nunca corta: la
// ventana de cálculo termina en AYER y el día de hoy se emite pending). La
// ventana days solo recorta el array; current/best van sobre todo el
// histórico hasta ayer. El GET no consulta gamification_streak_state.
func (s *streakService) GetStreaks(ctx *gin.Context, targetUserID int64, days int) (*gamification.StreaksResponse, error) {
	today := gametime.Today()
	windowStart := today.AddDate(0, 0, -(days - 1))

	resp := &gamification.StreaksResponse{
		Days: []gamification.StreakDay{},
	}

	hasUnseen, err := s.dao.HasUnseenSection(ctx, targetUserID, constants.GamificationSectionStreaks)
	if err != nil {
		customlogger.Error(ctx, "error checking gamification unseen", err, customlogger.TagMethod("GetStreaks"))
		return nil, fmt.Errorf("error al calcular rachas")
	}
	resp.HasUnseen = hasUnseen

	history, err := s.loadStreakHistory(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	snapshot := streakSnapshotFromHistory(history)

	resp.Strict.Current = snapshot.StrictCurrent
	resp.Flexible.Current = snapshot.FlexibleCurrent
	resp.Strict.Best = snapshot.StrictBest
	resp.Flexible.Best = snapshot.FlexibleBest

	resp.Days = windowDays(history.data, windowStart, today)
	return resp, nil
}

// ComputeCurrentStreaks solo los currents (trigger de racha D3): recalcula
// fresco contra la DB del histórico, misma lógica batch del GET.
func (s *streakService) ComputeCurrentStreaks(ctx *gin.Context, targetUserID int64) (int, int, error) {
	snapshot, err := s.ComputeSnapshot(ctx, targetUserID)
	if err != nil {
		return 0, 0, err
	}
	return snapshot.StrictCurrent, snapshot.FlexibleCurrent, nil
}

// ComputeSnapshot carga el histórico una sola vez y deriva el resumen que
// comparten el trigger de racha y los logros tras un finish (D7).
func (s *streakService) ComputeSnapshot(ctx *gin.Context, targetUserID int64) (*StreakSnapshot, error) {
	history, err := s.loadStreakHistory(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	return streakSnapshotFromHistory(history), nil
}

func streakSnapshotFromHistory(history *streakHistory) *StreakSnapshot {
	yesterday := gametime.Yesterday()
	return &StreakSnapshot{
		StrictCurrent:   backwardStreak(history.data, history.earliest, yesterday, history.data.strictStatus),
		FlexibleCurrent: backwardStreak(history.data, history.earliest, yesterday, history.data.flexibleStatus),
		StrictBest:      bestStreak(history.data, history.earliest, yesterday, history.data.strictStatus),
		FlexibleBest:    bestStreak(history.data, history.earliest, yesterday, history.data.flexibleStatus),
	}
}

// loadStreakHistory corre las 3 queries batch de D2 (memberships activos +
// días training hasta ayer + sesiones finished) y arma el data por día.
func (s *streakService) loadStreakHistory(ctx *gin.Context, targetUserID int64) (*streakHistory, error) {
	yesterday := gametime.Yesterday()

	memberships, err := s.dao.FindActiveGroupMemberships(ctx, targetUserID)
	if err != nil {
		customlogger.Error(ctx, "error finding memberships for streaks", err, customlogger.TagMethod("GetStreaks"))
		return nil, fmt.Errorf("error al calcular rachas")
	}
	groupIDs := make([]int64, len(memberships))
	// Alta del corredor por grupo: un día de calendario previo al date_start
	// de su membresía en ese grupo es historia ajena → skipped, no failed.
	joinByGroup := make(map[int64]time.Time, len(memberships))
	for i, m := range memberships {
		groupIDs[i] = m.GroupID
		join := utcDateToDay(m.DateStart)
		if cur, ok := joinByGroup[m.GroupID]; !ok || join.Before(cur) {
			joinByGroup[m.GroupID] = join
		}
	}

	history := &streakHistory{data: &streakData{assigned: map[string][]*int64{}, finished: map[int64]struct{}{}}, earliest: time.Time{}}
	if len(groupIDs) > 0 {
		if err := s.loadHistory(ctx, targetUserID, groupIDs, joinByGroup, joinQueryLowerBound(memberships), yesterday, history.data, &history.earliest); err != nil {
			return nil, err
		}
	}
	return history, nil
}

// joinQueryLowerBound es el piso `date >=` de la query de días: la fecha de
// alta más temprana entre las membresías, en el mismo calendario UTC que la
// columna date. Todo día anterior a su alta lo descarta daysBeforeMembership y
// no afecta current/best/earliest, así que recortarlo no cambia el resultado.
// Zero = sin cota: alguna membresía sin alta cargada puede tener histórico
// completo, y recortar por el alta de otro grupo lo perdería.
func joinQueryLowerBound(memberships []dbs.GroupUser) time.Time {
	var min time.Time
	for _, m := range memberships {
		if m.DateStart.IsZero() {
			return time.Time{}
		}
		y, mo, d := m.DateStart.UTC().Date()
		day := time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)
		if min.IsZero() || day.Before(min) {
			min = day
		}
	}
	return min
}

// utcDateToDay lleva un instante escaneado de una columna date (medianoche
// UTC: el DSN del repo fija TimeZone=UTC) a la medianoche equivalente en TZ
// Cordoba, para que las keys del histórico coincidan con los días de la
// ventana (que se arman con gametime.Today()).
func utcDateToDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, gametime.Location)
}

// previoAMembresía: el día de calendario pertenece a un grupo cuyo alta del
// corredor es posterior (o el grupo no tiene alta cargada) → no puede contar
// contra él (sin failed en ninguna racha; el día queda skipped).
func daysBeforeMembership(joinByGroup map[int64]time.Time, groupID int64, day time.Time) bool {
	join, ok := joinByGroup[groupID]
	if !ok || join.After(day) {
		return true
	}
	return false
}

// loadHistory corre las queries (b) y (c): días kind='training' de los
// grupos del usuario en [from, ayer] (from = alta mínima; zero deja el rango
// abierto al pasado porque best cubre TODO el histórico) y las runner sessions
// finished (batch por IN). Días previos a la membresía del corredor en su
// grupo no cargan: quedan skipped (sin failed) y no estiran earliest.
func (s *streakService) loadHistory(ctx *gin.Context, targetUserID int64, groupIDs []int64, joinByGroup map[int64]time.Time, from, yesterday time.Time, data *streakData, earliest *time.Time) error {
	trainingDays, err := s.dao.FindTrainingDaysUntil(ctx, groupIDs, from, yesterday)
	if err != nil {
		customlogger.Error(ctx, "error finding training days for streaks", err, customlogger.TagMethod("GetStreaks"))
		return fmt.Errorf("error al calcular rachas")
	}

	instanceIDs := make([]int64, 0, len(trainingDays))
	for i := range trainingDays {
		day := trainingDays[i]
		dayDate := utcDateToDay(day.Date)
		if daysBeforeMembership(joinByGroup, day.GroupID, dayDate) {
			continue
		}
		key := dayDate.Format("2006-01-02")
		data.assigned[key] = append(data.assigned[key], day.SessionInstanceID)
		if day.SessionInstanceID != nil {
			instanceIDs = append(instanceIDs, *day.SessionInstanceID)
		}
		if earliest.IsZero() || dayDate.Before(*earliest) {
			*earliest = dayDate
		}
	}

	if len(instanceIDs) == 0 {
		return nil
	}
	sessions, err := s.dao.FindFinishedRunnerSessions(ctx, instanceIDs, targetUserID)
	if err != nil {
		customlogger.Error(ctx, "error finding finished sessions for streaks", err, customlogger.TagMethod("GetStreaks"))
		return fmt.Errorf("error al calcular rachas")
	}
	for i := range sessions {
		data.finished[sessions[i].SessionInstanceID] = struct{}{}
	}
	return nil
}

// backwardStreak cuenta la racha que termina en ayer, retrocediendo desde
// ahí: corre con completed, corta con failed; skipped pasa de largo. Un hoy
// pending no interrumpe la racha porque el loop nunca llega a hoy.
func backwardStreak(data *streakData, earliest, yesterday time.Time, statusFor func(time.Time) string) int {
	if earliest.IsZero() {
		return 0
	}
	run := 0
	for d := yesterday; !d.Before(earliest); d = d.AddDate(0, 0, -1) {
		st := statusFor(d)
		if st == gamification.DayStatusFailed {
			break
		}
		if st == gamification.DayStatusCompleted {
			run++
		}
	}
	return run
}

func bestStreak(data *streakData, earliest, yesterday time.Time, statusFor func(time.Time) string) int {
	if earliest.IsZero() {
		return 0
	}
	run, best := 0, 0
	for d := earliest; !d.After(yesterday); d = d.AddDate(0, 0, 1) {
		switch statusFor(d) {
		case gamification.DayStatusCompleted:
			run++
			if run > best {
				best = run
			}
		case gamification.DayStatusFailed:
			run = 0
		}
	}
	return best
}

// windowDays emite el array del query days: desde hoy-(days-1) hasta HOY
// inclusive, con hoy siempre pending (nuestro cálculo termina en ayer).
// Días sin datos del histórico salen skipped.
func windowDays(data *streakData, windowStart, today time.Time) []gamification.StreakDay {
	days := make([]gamification.StreakDay, 0, int(today.Sub(windowStart).Hours()/24)+1)
	for d := windowStart; !d.After(today); d = d.AddDate(0, 0, 1) {
		item := gamification.StreakDay{
			Date:           d.Format("2006-01-02"),
			StrictStatus:   gamification.DayStatusSkipped,
			FlexibleStatus: gamification.DayStatusSkipped,
		}
		if !d.Before(today) {
			item.StrictStatus = gamification.DayStatusPending
			item.FlexibleStatus = gamification.DayStatusPending
		} else {
			item.StrictStatus = data.strictStatus(d)
			item.FlexibleStatus = data.flexibleStatus(d)
		}
		days = append(days, item)
	}
	return days
}
