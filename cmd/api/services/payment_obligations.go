package services

import (
	"time"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// Obligaciones de pago calculadas (change cobros-pendientes-y-vencimientos,
// design D3). Las cuotas se crean de a una: la N+1 recién existe cuando se paga
// la N, así que lo que un corredor todavía debe no está en ninguna tabla. Acá se
// deriva a partir del alta, el monto y las cuotas pagadas, con las mismas
// fechas que usa el motor de cuotas (installment_engine.go).

// obligationCycle es el ciclo de una membresía de equipo o de una suscripción
// de tier: alta, monto de cada cuota y cuántas cuotas se pagaron.
type obligationCycle struct {
	Start  time.Time
	Amount float64
	Paid   int
	Free   []dbs.FreePeriod // meses que no se cobraron: no son cuotas
}

// obligation es una cuota esperada que todavía no se pagó.
type obligation struct {
	Number  int
	DueDate time.Time
	Amount  float64
}

// maxObligations acota el cálculo: 10 años de cuotas mensuales.
const maxObligations = 120

// obligationDueDate es el vencimiento de la cuota k, con la misma cadena que
// BuildNextInstallment: la #1 vence en el alta, la #2 un mes después y cada una
// de las siguientes un mes después de la anterior. Se encadena en vez de sumar
// (k-1) meses al alta porque AddDate normaliza las fechas de fin de mes
// (31/1 + 1 mes = 3/3), y así queda igual a la cuota que crea el webhook.
func obligationDueDate(start time.Time, k int) time.Time {
	due := start
	for i := 2; i <= k; i++ {
		due = due.AddDate(0, 1, 0)
	}
	return due
}

// inFreePeriod indica si un vencimiento cae en un tramo sin cuota, y si ese
// tramo sigue abierto. Lo que vence el mismo día en que se dejó de cobrar
// todavía se debe; lo que vence el día en que se vuelve a cobrar, también.
func inFreePeriod(due time.Time, periods []dbs.FreePeriod) (free, open bool) {
	day := argentinaDay(due)
	for _, p := range periods {
		if !day.After(argentinaDay(p.From)) {
			continue
		}
		if p.To == nil {
			return true, true
		}
		if day.Before(argentinaDay(*p.To)) {
			return true, false
		}
	}
	return false, false
}

// each recorre las cuotas sin pagar en orden hasta que visit devuelva false. Los
// meses de un tramo sin cuota no se numeran: la siguiente cuota lleva el número
// que sigue a la última que sí existió.
func (c obligationCycle) each(visit func(obligation) bool) {
	if c.Amount <= 0 {
		return
	}
	due := c.Start
	for number, months := 1, 0; number <= c.Paid+maxObligations && months < 2*maxObligations+c.Paid; months++ {
		if months > 0 {
			due = due.AddDate(0, 1, 0)
		}
		free, open := inFreePeriod(due, c.Free)
		if open {
			return
		}
		if free {
			continue
		}
		if number > c.Paid && !visit(obligation{Number: number, DueDate: due, Amount: c.Amount}) {
			return
		}
		number++
	}
}

// nextObligation es la próxima cuota sin pagar de un ciclo, o false si no hay:
// el ciclo no tiene monto o el equipo dejó de cobrar.
func nextObligation(c obligationCycle) (next obligation, ok bool) {
	c.each(func(o obligation) bool {
		next, ok = o, true
		return false
	})
	return next, ok
}

// obligationsUntil devuelve las cuotas sin pagar que vencen hasta el día de
// until inclusive, en hora argentina.
func obligationsUntil(c obligationCycle, until time.Time) []obligation {
	limit := argentinaDay(until)
	var out []obligation
	c.each(func(o obligation) bool {
		if argentinaDay(o.DueDate).After(limit) {
			return false
		}
		out = append(out, o)
		return true
	})
	return out
}

// isOverdue indica si una cuota con ese vencimiento ya venció hoy: el día del
// vencimiento es anterior a hoy, en hora argentina. Vencer hoy no es estar
// vencida (design D4).
func isOverdue(due, today time.Time) bool {
	return argentinaDay(due).Before(argentinaDay(today))
}

// countOverdue cuenta las cuotas sin pagar de un ciclo que ya vencieron.
func countOverdue(c obligationCycle, today time.Time) int {
	n := 0
	for _, o := range obligationsUntil(c, argentinaDay(today).AddDate(0, 0, -1)) {
		if isOverdue(o.DueDate, today) {
			n++
		}
	}
	return n
}

// membershipDebt son las cuotas sin pagar de una membresía de equipo que vencen
// hoy o antes, incluida la #1 (vence en el alta). Es lo que impide dejar el
// equipo. Se calcula en el momento desde la membresía: no depende de que la
// cuota exista como fila (la N+1 recién se crea al pagar la N) ni de la cuota
// que tenga el equipo hoy: si dejó de cobrar, lo que ya había vencido se debe.
func membershipDebt(tu *dbs.TeamUser, now time.Time) []obligation {
	if tu == nil || tu.AssignmentDate.IsZero() {
		return nil
	}
	return obligationsUntil(membershipCycle(tu), now)
}

// membershipOverdue cuenta las cuotas de una membresía que ya vencieron (vencer
// hoy no es estar vencida). Es el has_debt del estado de cuenta.
func membershipOverdue(tu *dbs.TeamUser, now time.Time) int {
	if tu == nil || tu.AssignmentDate.IsZero() {
		return 0
	}
	return countOverdue(membershipCycle(tu), now)
}

// membershipCycle es el ciclo de cuotas de una membresía de equipo. Los dos
// helpers de arriba descartan una fecha de alta vacía: contaría cuotas desde el
// año 1.
func membershipCycle(tu *dbs.TeamUser) obligationCycle {
	return obligationCycle{Start: tu.AssignmentDate, Amount: tu.InitAmount, Paid: tu.PaidInstallments, Free: tu.FreePeriods}
}

// argentinaDay es la medianoche, en hora argentina, del día de t.
func argentinaDay(t time.Time) time.Time {
	a := t.In(argentinaTZ)
	return time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, argentinaTZ)
}
