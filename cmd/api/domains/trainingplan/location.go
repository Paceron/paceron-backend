package trainingplan

// Location es el shape {lat,lng,label?} compartido entre PlanActivity.DefaultLocation
// (este paquete) y GroupAssignment.Location (change de calendario).
type Location struct {
	Lat   float64 `json:"lat"`
	Lng   float64 `json:"lng"`
	Label *string `json:"label,omitempty"`
}
